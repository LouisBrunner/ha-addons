{
	email {{ .email }}
	{{ if .debug }}
	debug
	{{ end }}
	{{ if .local_certs }}
	local_certs
	{{ end }}
	admin off
	{{ if .cloudflare_api_token }}
	acme_dns cloudflare {env.CLOUDFLARE_API_TOKEN}
	{{ end }}
	servers {
		timeouts {
			read_header 60s
			read_body 5m
			write 5m
			idle 60s
		}
		{{ if .trusted_proxies }}
		trusted_proxies static {{ range .trusted_proxies }}{{ . }} {{ end }}
		{{ end }}
		{{ if .client_ip_headers }}
		client_ip_headers {{ range .client_ip_headers }}{{ . }} {{ end }}
		{{ end }}
	}
	import /config/global.d/*.caddy
}

{{ $hardening := .hardening }}
{{ if $hardening.block_scanner_probes }}
(block_probes) {
	@probe {
		{{ range $hardening.block_scanner_probes }}
		path {{ . }}
		{{ end }}
		import /config/probes.d/*.caddy
	}
	respond @probe 403
}
{{ end }}

{{ $base_domain := .base_domain }}
{{ $max_body_size := .max_body_size_megabytes }}
{{ range .subdomains }}
{{ $body_size := $max_body_size }}
{{ if hasKey . "max_body_size_megabytes" }}{{ $body_size = .max_body_size_megabytes }}{{ end }}
{{ .name }}.{{ $base_domain }} {
	log
	{{ if $hardening.block_scanner_probes }}
	import block_probes
	{{ end }}
	{{ if $body_size }}
	request_body {
		max_size {{ $body_size }}MB
	}
	{{ end }}
	{{ if $hardening.rate_limit.events }}
	rate_limit {
		zone {{ .name }}_limit {
			key {client_ip}
			events {{ $hardening.rate_limit.events }}
			window {{ $hardening.rate_limit.window }}
		}
	}
	{{ end }}
	header {
		{{ if $hardening.hsts.max_age_seconds }}
		Strict-Transport-Security "max-age={{ $hardening.hsts.max_age_seconds | int }}{{ if $hardening.hsts.include_subdomains }}; includeSubDomains{{ end }}"
		{{ end }}
		X-Content-Type-Options "nosniff"
		Referrer-Policy "same-origin"
		{{ if $hardening.permissions_policy }}
		Permissions-Policy "{{ range $i, $f := $hardening.permissions_policy }}{{ if $i }}, {{ end }}{{ $f }}=(){{ end }}"
		{{ end }}
		Cross-Origin-Opener-Policy "same-origin"
		Cross-Origin-Embedder-Policy "credentialless"
		{{ if $hardening.frame_busting }}
		X-Frame-Options "DENY"
		+Content-Security-Policy "frame-ancestors 'none'"
		{{ end }}
		-X-Powered-By
		{{ if .no_store }}
		Cache-Control "no-store"
		{{ end }}
	}
	import /config/sites.d/{{ .name }}/*.caddy
	reverse_proxy {{ .upstream }}
}
{{ end }}

:8080 {
	handle /healthz {
		respond 200
	}

	respond 421
}

import /config/extra.d/*.caddy
