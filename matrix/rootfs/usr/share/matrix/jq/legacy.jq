{
  homeserver: {address: $homeserver, domain: $server_name},
  appservice: {
    address: ("http://127.0.0.1:" + ($port | tostring)),
    hostname: "127.0.0.1",
    port: $port,
    database: {type: "sqlite3-fk-wal", uri: ("file:/data/bridges/" + $name + "/bridge.db?_txlock=immediate")},
    id: $name,
    bot: {username: ($name + "bot")},
    as_token: $as_token,
    hs_token: $hs_token
  },
  bridge: ({
    username_template: ($name + "_{{.}}"),
    permissions: {($owner): "admin"},
    login_shared_secret_map: {($server_name): ("as_token:" + $double_puppet_token)}
  } + $network),
  logging: {min_level: (if $debug then "debug" else "info" end), writers: [{type: "stdout", format: "pretty"}]}
}
