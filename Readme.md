# Bankdata to local opensearch

recommendation: Start with [nono](https://nono.sh) to shrink communication.

Example Profile file:

```json
{
  "meta": {
    "name": "bank-go"
  },
  "groups": {
    "include": ["go_runtime"]
  },
  "workdir": {
    "access": "readwrite"
  },
  "filesystem": {
    "allow": ["~/.cache/go-build", "/tmp"],
    "read": ["path to config.jsonl"]
  },
  "network": {
    "allow_domain": ["fints2.atruvia.de"], // your bank api gateway (see blz.properties)
    "open_port": [9200]
  }
}
```

and start with

```
nono run --profile bank-go --allow-cwd -- go run . fetch --configfile ~/your_config.jsonl
```
