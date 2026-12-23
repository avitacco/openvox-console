# What openvoxdb holds for `trusted`

2026-12-23 (UTC), dev stack: openvoxserver 8.x with its openvoxdb terminus,
openvoxdb 8.15.0, and a throwaway agent whose certificate carries `pp_role`
and the unregistered OID `1.3.6.1.4.1.34380.1.2.77`.

- openvoxdb stores a `trusted` fact for every node, with `certname`,
  `authenticated`, `extensions`, `domain`, `hostname` and `external`. A
  registered extension is keyed by its short name (`pp_role`), any other by
  its OID, dots included.

| The node sends its own `trusted` | What openvoxdb then holds |
| --- | --- |
| as an external fact, by `puppet facts upload` | the server's value |
| as an external fact, in an agent run | the server's value (other forged facts in the same run were stored) |
| straight to openvoxdb's command API on 8081, with its own node certificate | **the node's value** |

openvoxserver's terminus sets `trusted` from the certificate after the node's
facts, so a node cannot forge it through the server. openvoxdb itself accepts
commands from any certificate the CA signed unless it has a certificate
allowlist. This stack has none (`OPENVOXDB_CERTIFICATE_ALLOWLIST` is empty),
and its container also answers commands on plain HTTP port 8080, without a
certificate, to anything on its network.

The hole is not specific to `trusted`: the same request can set any fact of
any node, and so already decides what today's rules match.
