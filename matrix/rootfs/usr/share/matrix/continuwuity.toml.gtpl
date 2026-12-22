[global]
server_name = {{ .server_name | toJson }}
address = "0.0.0.0"
port = 8008
database_path = "/data/matrix/db"
log = {{ if .debug }}"debug"{{ else }}"info"{{ end }}
admins_list = [{{ .owner_mxid | toJson }}]
allow_registration = {{ .allow_registration }}
{{- if .registration_token }}
registration_token = {{ .registration_token | toJson }}
{{- end }}
allow_federation = {{ .allow_federation }}
allow_encryption = {{ .allow_encryption }}
allow_public_room_directory_over_federation = {{ .allow_public_room_directory }}
lockdown_public_room_directory = {{ not .allow_public_room_directory }}
max_request_size = {{ .max_request_size }}

[global.well_known]
client = {{ printf "https://%s" .hostname | toJson }}
server = {{ printf "%s:443" .hostname | toJson }}
{{- if .oidc }}

[global.oauth.oidc]
discovery_url = {{ .oidc.issuer | toJson }}
client_id = {{ .oidc.client_id | toJson }}
client_secret = {{ .oidc.client_secret | toJson }}
prompt_for_localpart = false
{{- if .oidc.provider_name }}
provider_name = {{ .oidc.provider_name | toJson }}
{{- end }}
{{- end }}
