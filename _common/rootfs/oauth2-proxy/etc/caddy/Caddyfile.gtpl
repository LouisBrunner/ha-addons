{
	http_port 3000
	auto_https off
	admin off
	default_bind 0.0.0.0
	servers {
		trusted_proxies static 172.30.33.0/24
		client_ip_headers Cf-Connecting-Ip
	}
}

{{ .hostname }}:3000 {
	log

	route {
		import extra-routes.d/*.caddy

		handle /oauth2/* {
			reverse_proxy http://127.0.0.1:4180 {
				header_up X-Forwarded-Proto {http.request.header.X-Forwarded-Proto}
			}
		}

		reverse_proxy http://127.0.0.1:4180 {
			method GET
			rewrite /oauth2/auth
			header_up X-Forwarded-Proto {http.request.header.X-Forwarded-Proto}
			header_up X-Auth-Request-Redirect https://{host}{uri}

			@accepted status 2xx
			handle_response @accepted {
				request_header +X-Auth-Request-User "{http.reverse_proxy.header.X-Auth-Request-User}"
				request_header +X-Auth-Request-Email "{http.reverse_proxy.header.X-Auth-Request-Email}"

				reverse_proxy http://127.0.0.1:{{ .upstream_port }} {
					header_up X-Forwarded-Proto {http.request.header.X-Forwarded-Proto}
					import extra-headers.d/*.caddy
				}
			}

			handle_response {
				redir * https://{{ .hostname }}/oauth2/sign_in?rd=https://{host}{uri} 302
			}
		}
	}
}

:3000 {
	handle /healthz {
		respond 200
	}

	respond 421
}
