# When the hub restarts

Stop the hub with SIGINT or SIGTERM (Ctrl+C, `systemctl stop`, `docker stop`). It then writes every
changed session to the archive once more. The hub writes the sessions that changed every 30
seconds while they run (`-archive-interval`), and at once when a session ends.

- **After a clean stop** the hub starts again without a wait. Sessions that have not ended are
  back with all their events.
- **After a crash** the events after the last write are lost on the hub, but the participants have
  them, and their clients fill them in by themselves. Until a participant has done so, for at
  most `-restore-wait` (10 seconds), commands of a session that has not ended fail with
  `unavailable`. Repeat the command; nothing is lost or stored twice.
- Users, keys, tenants and memberships are files in the hub repository and survive. Access
  tokens do not: clients sign in again.
- Releases survive too (see [Release what a session created](../participate/release-a-session.md)):
  a session whose grace period ended while the hub was down is released at start, and a release
  that the stop cut off is completed, once.
- A known gap (issue #47): a session that the hub never wrote to the archive is unknown after a
  crash until a participant offers a whole copy of its log.
