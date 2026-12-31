`vcs ci artifact get` now refuses an artifact whose name is a path, such as `../x`. The name comes from the server, so it could put a file outside the folder you chose.
