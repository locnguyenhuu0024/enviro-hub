Uri? parseServerUrl(String input) {
  final url = Uri.tryParse(input.trim());
  if (url == null ||
      (url.scheme != 'http' && url.scheme != 'https') ||
      !url.hasAuthority ||
      url.host.isEmpty ||
      url.authority.contains('@') ||
      url.hasQuery ||
      url.hasFragment ||
      url.port > 65535) {
    return null;
  }
  return url;
}

bool isPublicHttp(Uri url) {
  if (url.scheme != 'http') return false;
  final host = url.host.toLowerCase().replaceFirst(RegExp(r'\.$'), '');
  if (host == 'localhost' ||
      host.endsWith('.localhost') ||
      host.endsWith('.local')) {
    return false;
  }

  if (host.contains(':')) {
    // Uri validates IPv6 syntax. Normalize the loopback spelling and prefixes.
    final address = Uri.parseIPv6Address(host);
    final loopback =
        address.take(15).every((byte) => byte == 0) && address.last == 1;
    final uniqueLocal = address.first & 0xfe == 0xfc;
    final linkLocal = address.first == 0xfe && address[1] & 0xc0 == 0x80;
    return !(loopback || uniqueLocal || linkLocal);
  }

  final parts = host.split('.');
  if (parts.length != 4 ||
      parts.any((part) => !RegExp(r'^(0|[1-9][0-9]{0,2})$').hasMatch(part))) {
    return true;
  }
  final bytes = parts.map(int.parse).toList();
  if (bytes.any((byte) => byte > 255)) return true;
  final [a, b, _, _] = bytes;
  return !(a == 10 ||
      a == 127 ||
      (a == 169 && b == 254) ||
      (a == 172 && b >= 16 && b <= 31) ||
      (a == 192 && b == 168));
}
