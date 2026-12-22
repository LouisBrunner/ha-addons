{{ $base := trimSuffix "/" .base_path }}
handle {{ $base }}/fever {
	reverse_proxy http://127.0.0.1:7070
}
handle {{ $base }}/fever/* {
	reverse_proxy http://127.0.0.1:7070
}
