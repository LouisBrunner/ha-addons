# The PDS request logger doesn't redact cookies, which carry the /account session.
{
	gsub(/"cookie":"[^"]*"/, "\"cookie\":\"[redacted]\"")
	gsub(/"set-cookie":(\[[^]]*\]|"[^"]*")/, "\"set-cookie\":\"[redacted]\"")
	print
	fflush()
}
