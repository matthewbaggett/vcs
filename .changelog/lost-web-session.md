A token write no longer moves a session file into the vault, so a `vcs` up to v0.0.16 stays
signed in. `session login` and `session import` name each file that they move. `session status`
names the cause of a bad session, and shows the time of the sign-in.
