# Easy way for auto adding images to k3s

Date: 2024-10-2

## Status

Accepted

## Context

Since the feature for embedded registry, the users appeared with a question about having to manually import images, especially in edge environments.

As a result, there is a need for a folder that can handle this action, where every image there will be watched by a controller for changes or new images; these new images or new changes will be added to the containerd image store.

The controller will watch the agent/images folder that is the default folder for the images. As the first iteration of the controller, it will mainly work with the default image folder, but in the future we can set it to watch more folders.

The main idea for the controller is to create a map for the file info maintaining the state for the files; with that we can see if a file was modified and if the size changed.

### Map to handle the state from the files

This map will have the entire filepath of the file in the `key` value, since we can get the value from the key with only the `event.Name`

```go
    map[string]fs.FileInfo
```

### Why use fsnotify

With this library we can easily use it on any Linux distro without the need to port for a specific distro, and it can also run on Windows.

The main idea for the watch will be taking care of the last time that the image file was modified.

fsnotify has a great toolset for handling changes in files, since the code will have a channel to receive events such as CREATE, RENAME, REMOVE and WRITE.

### How the controller will work with the events

When the controller receives an event saying that a file was created, it will add it to the map and import the image if the event that it has received is not a directory.

When the controller receives an event saying that a file was written, it will verify if the file has the size changed and if the file has the time modified based on the time and size from the state.

When the controller receives an event saying that a file was renamed, or removed, it will delete this file from the state. When a file is renamed, it creates a new file with the same information but with the new name, so the watcher will send to the controller an event saying that a file was created.

## Decision

- We will implement auto importing of images in the containerd image store, by using a watcher on the agent/images folder.

## Consequences

Good:
- Better use of embedded containerd image store.
- Fsnotify is an indirect dependency that upstream uses

Bad:
- The need for another dependency