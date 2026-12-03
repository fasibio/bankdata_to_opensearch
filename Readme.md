# Bankdata to local opensearch

Proosle: Start with [nono](nono.sh) to shrink communication.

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
