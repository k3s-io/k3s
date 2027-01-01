require "digest"
require "fileutils"
require "ipaddr"
require "tmpdir"

def leapPrivateNetworkConfig(vm)
  networks = vm.networks.select { |type, _| type == :private_network }
  options = networks.first[1]
  address = options.fetch(:ip)
  subnet = IPAddr.new("#{address}/#{options.fetch(:netmask)}")

  vm.provision "Configure Leap eth1", type: "shell", inline: <<~SHELL
      set -eu
      iface=""
      for attempt in $(seq 1 60); do
        iface=$(ip -4 route show #{subnet}/#{subnet.prefix} | sed -n 's/.* dev \\([^ ]*\\).*/\\1/p' | head -n 1)
        [ -n "$iface" ] && break
        sleep 1
      done
      if [ -z "$iface" ]; then
        echo "No interface found for #{subnet}/#{subnet.prefix}" >&2
        exit 1
      fi
      connection=$(nmcli -g GENERAL.CONNECTION device show "$iface")
      mac=$(cat "/sys/class/net/$iface/address")
      cat > /etc/systemd/network/10-k3s-eth1.link <<EOF
      [Match]
      MACAddress=$mac
      [Link]
      Name=eth1
      EOF
      if [ "$iface" != "eth1" ]; then
        nmcli device set "$iface" managed no
        ip link set "$iface" down
        ip link set "$iface" name eth1
        nmcli device set eth1 managed yes
      fi
      if [ -n "$connection" ] && [ "$connection" != "--" ]; then
        nmcli connection delete "$connection"
      fi
      nmcli connection add type ethernet ifname eth1 con-name k3s-eth1 \\
        ipv4.method manual ipv4.addresses #{address}/#{subnet.prefix} ipv4.never-default yes
      nmcli connection up k3s-eth1
    SHELL
end

def defaultOSConfigure(vm)
  box = vm.box.to_s
  if box.include?("ubuntu")
    vm.provision "Set DNS", type: "shell", inline: "netplan set ethernets.eth0.nameservers.addresses=[8.8.8.8,1.1.1.1]; netplan apply", run: 'once'
    if box.include?("26.04")
      # Bento Ubuntu 26.04 requires UEFI: https://github.com/chef/bento/issues/1684
      workspace = Digest::SHA256.hexdigest(File.expand_path(Dir.pwd))[0, 16]
      nvram = File.join(Dir.tmpdir, "k3s-vagrant-#{Process.uid}", workspace, "#{vm.hostname}_VARS.fd")
      FileUtils.mkdir_p(File.dirname(nvram))
      FileUtils.cp("/usr/share/OVMF/OVMF_VARS_4M.fd", nvram) unless File.exist?(nvram)
      vm.provider "libvirt" do |v|
        v.driver = "kvm"
        v.loader = "/usr/share/OVMF/OVMF_CODE_4M.fd"
        v.nvram = nvram
      end
    end
  elsif box.include?("opensuse/leap")
    leapPrivateNetworkConfig(vm)
    if box == "opensuse/leap-16.1"
      vm.box_url = "https://download.opensuse.org/distribution/leap/16.1/appliances/Leap-16.1-Minimal-VM.x86_64-Vagrant.box"
      vm.box_check_update = false
    end
    vm.provision "Disable firewall", type: "shell", inline: "systemctl disable --now firewalld"
    vm.provision "Install Leap dependencies", type: "shell", inline: "zypper --non-interactive install -y container-selinux procps which"
  elsif box.include?("rocky") || box.include?("centos")
    vm.provision "Disable firewall", type: "shell", inline: "systemctl stop firewalld"
  elsif box.include?("alpine")
    vm.provision "Install tools", type: "shell", inline: "apk add coreutils"
  end 
end

# getInstallType is used to control which version of k3s to install
# To install a specific version, set release_version to the version number
# To install a specific commit, set release_version to the commit SHA
# To install the latest commit from a branch, leave release_version empty 
# and set release_channel to "commit" and set branch to the branch name 
def getInstallType(vm, release_version, branch, release_channel='')
  if release_version == "skip"
    install_type = "INSTALL_K3S_SKIP_DOWNLOAD=true"
  elsif !release_version.empty? && release_version.start_with?("v1")
    return "INSTALL_K3S_VERSION=#{release_version}"
  elsif !release_version.empty?
    commitDepsInstall(vm)
    return "INSTALL_K3S_COMMIT=#{release_version} GITHUB_TOKEN=#{ENV['GITHUB_TOKEN']}"
  elsif !release_channel.empty? && release_channel != "commit"
    return "INSTALL_K3S_CHANNEL=#{release_channel}"
  else
    commitDepsInstall(vm)
    scripts_location = Dir.exist?("./scripts") ? "./scripts" : "../scripts" 
    # Grabs the last 5 commit SHA's from the given branch, then purges any commits that do not have a passing CI build
    # MicroOS requires it not be in a /tmp/ or other root system folder
    vm.provision "Get latest commit", type: "shell", path: scripts_location +"/latest_commit.sh", env: {GITHUB_TOKEN:ENV['GITHUB_TOKEN']}, args: [branch, "/tmp/k3s_commits"]
    return "INSTALL_K3S_COMMIT=$(head\ -n\ 1\ /tmp/k3s_commits) GITHUB_TOKEN=#{ENV['GITHUB_TOKEN']}"
  end
end

def addCoverageDir(vm, role, gocover)
  if gocover.empty?
    return
  end
  service = role.include?("agent") ? "k3s-agent" : "k3s" 
    script = <<~SHELL
      mkdir -p /tmp/k3scov
      echo -e 'GOCOVERDIR=/tmp/k3scov' >> /etc/default/#{service}
      systemctl daemon-reload
    SHELL
    vm.provision "go coverage", type: "shell", inline: script 
end

# ghcrRegistries returns a registries.yaml that pulls the K3s system images from GHCR,
# the same as WriteRegistries in tests/client.go. Set it with k3s.registries.
def ghcrRegistries
  <<~'YAML'
    mirrors:
      docker.io:
        endpoint:
          - "https://ghcr.io"
        rewrite:
          "^rancher/(.*)$": "k3s-io/$1"
  YAML
end

def getHardenedArg(vm, hardened, scripts_location)
  if hardened.empty? 
    return ""
  end
  hardened_arg = <<~HARD
    protect-kernel-defaults: true
    secrets-encryption: true
    kube-controller-manager-arg:
      - 'terminated-pod-gc-threshold=10'
    kubelet-arg:
      - 'streaming-connection-idle-timeout=5m'
      - 'make-iptables-util-chains=true'
      - 'event-qps=0'
      - "tls-cipher-suites=TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305,TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305"
    kube-apiserver-arg:
      - 'audit-log-path=/var/lib/rancher/k3s/server/logs/audit.log'
      - 'audit-policy-file=/var/lib/rancher/k3s/server/audit.yaml'
      - 'audit-log-maxage=30'
      - 'audit-log-maxbackup=10'
      - 'audit-log-maxsize=100'
      - 'service-account-extend-token-expiration=false'
  HARD
 
  if hardened == "psa" || hardened == "true"
    vm.provision "Set kernel parameters", type: "shell", path: scripts_location + "/harden.sh", args: [ "psa" ]
    hardened_arg += "  - 'admission-control-config-file=/var/lib/rancher/k3s/server/psa.yaml'"
  elsif hardened == "psp"
      vm.provision "Set kernel parameters", type: "shell", path: scripts_location + "/harden.sh"
      hardened_arg += "  - 'enable-admission-plugins=NodeRestriction,NamespaceLifecycle,ServiceAccount,PodSecurityPolicy'"
  else 
    puts "Invalid E2E_HARDENED option"
    exit 1
  end
  if vm.box.to_s.include?("ubuntu")
    vm.provision "Install kube-bench", type: "shell", inline: <<-SHELL
    export KBV=0.15.0
    curl -L "https://github.com/aquasecurity/kube-bench/releases/download/v${KBV}/kube-bench_${KBV}_linux_amd64.deb" -o "kube-bench_${KBV}_linux_amd64.deb"
    dpkg -i "./kube-bench_${KBV}_linux_amd64.deb"
    SHELL
  end
  return hardened_arg
end

def commitDepsInstall(vm)
  box = vm.box.to_s
  if box.include?("ubuntu")
    vm.provision "Install commit install dependencies", type: "shell", inline: "apt install -y jq unzip"
  elsif box.downcase.include?("leap") || box.include?("Tumbleweed")
    vm.provision "Install commit install dependencies", type: "shell", inline: "zypper install -y jq unzip"
  elsif box.include?("rocky")
    vm.provision "Install commit install dependencies", type: "shell", inline: "dnf install -y jq unzip"
  elsif box.include?("centos")
    vm.provision "Install commit install dependencies", type: "shell", inline: "yum install -y jq unzip"
  elsif box.include?("alpine")
    vm.provision "Install commit install dependencies", type: "shell", inline: "apk add coreutils unzip"
  end 
end

def dockerInstall(vm)
  vm.provider "libvirt" do |v|
    v.memory = NODE_MEMORY + 1024
  end
  vm.provider "virtualbox" do |v|
    v.memory = NODE_MEMORY + 1024
  end
  box = vm.box.to_s
  if box.include?("ubuntu")
    vm.provision "shell", inline: "apt update; apt install -y docker.io"
  elsif box.downcase.include?("leap")
    vm.provision "shell", inline: "zypper install -y docker apparmor-parser && systemctl enable --now docker"
  elsif box.include?("microos")
    vm.provision "shell", inline: "transactional-update pkg install -y docker apparmor-parser"
    vm.provision 'docker-reload', type: 'reload', run: 'once'
    vm.provision "shell", inline: "systemctl enable --now docker"
  elsif box.include?("rocky")
    vm.provision "shell", inline: "dnf config-manager --add-repo https://download.docker.com/linux/centos/docker-ce.repo"
    vm.provision "shell", inline: "dnf install -y docker-ce"
  end
end

# cri-dockerd 0.4.11 speaks Docker API 1.44, the minimum Docker 29 accepts; bump it if Docker raises that floor.
def criDockerdInstall(vm, version = "0.4.11")
  vm.provision "Install cri-dockerd", type: "shell", inline: <<~SHELL
    set -e
    case $(uname -m) in x86_64) ARCH=amd64;; aarch64) ARCH=arm64;; esac
    curl -sfL https://github.com/Mirantis/cri-dockerd/releases/download/v#{version}/cri-dockerd-#{version}.${ARCH}.tgz | tar -xz -C /tmp
    install -m 0755 /tmp/cri-dockerd/cri-dockerd /usr/local/bin/cri-dockerd
    for unit in cri-docker.service cri-docker.socket; do
      curl -sfL -o /etc/systemd/system/$unit https://raw.githubusercontent.com/Mirantis/cri-dockerd/v#{version}/packaging/systemd/$unit
    done
    mkdir -p /etc/systemd/system/cri-docker.service.d
    cat > /etc/systemd/system/cri-docker.service.d/k3s.conf <<EOF
    [Service]
    ExecStart=
    ExecStart=/usr/local/bin/cri-dockerd --container-runtime-endpoint fd:// --cni-bin-dir=/var/lib/rancher/k3s/data/cni --cni-conf-dir=/var/lib/rancher/k3s/agent/etc/cni/net.d --streaming-bind-addr=127.0.0.1
    EOF
    systemctl daemon-reload
    systemctl enable --now cri-docker.socket
  SHELL
end
