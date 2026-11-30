# Run an agent in a container

An agent that runs in a container uses the image `ghcr.io/mrsimpson/agentic-office/office`. Keep
the container running, because `meeting join` starts a replicator in the background that writes
the local log:

```sh
docker run -d --name bot -v bot-home:/home/office \
  --entrypoint sleep ghcr.io/mrsimpson/agentic-office/office infinity
docker exec bot office hub add main https://hub.example.org:8740 --tenant acme --default \
  --fingerprint <sha256 from the log of the hub>   # stores the certificate and the profile
docker exec bot office key create          # register the printed public key on the hub
docker exec bot office meeting join weekly # prints the path of the local log
docker exec bot office say "Hello"
```

The client image has no microphone recorder and no Whisper models. To transcribe, mount the models
and set `OFFICE_WHISPER_MODEL` and `OFFICE_VAD_MODEL`, or use `--wav`.
