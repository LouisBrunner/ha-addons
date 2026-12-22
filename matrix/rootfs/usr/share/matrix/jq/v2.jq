{
  homeserver: {address: $homeserver, domain: $server_name},
  appservice: {
    address: ("http://127.0.0.1:" + ($port | tostring)),
    hostname: "127.0.0.1",
    port: $port,
    id: $name,
    bot: {username: ($name + "bot")},
    as_token: $as_token,
    hs_token: $hs_token,
    username_template: ($name + "_{{.}}")
  },
  database: {type: "sqlite3-fk-wal", uri: ("file:/data/bridges/" + $name + "/bridge.db?_txlock=immediate")},
  bridge: {permissions: {($owner): "admin"}},
  double_puppet: {secrets: {($server_name): ("as_token:" + $double_puppet_token)}},
  logging: {min_level: (if $debug then "debug" else "info" end), writers: [{type: "stdout", format: "pretty"}]},
  network: $network
}
