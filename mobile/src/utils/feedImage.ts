// Never attach session headers to server-supplied hosts, redirects or query strings.
export function isFeedImagePath(path: string): boolean {
  return /^\/api\/feed\/[a-zA-Z0-9_-]{1,64}\/media\/[0-3]$/.test(path);
}

export function feedImageSource(path: string, base: string, token: string | null) {
  if (!token || !isFeedImagePath(path)) return undefined;
  return { uri: base + path, headers: { Authorization: 'Bearer ' + token, 'X-Feed-Privacy': '1' } };
}

export function feedThumbnailSource(path: string, base: string, token: string | null) {
  if (!token || !/^\/api\/feed\/[a-zA-Z0-9_-]{1,64}\/thumbnail\/[0-3]$/.test(path)) return undefined;
  return { uri: base + path, headers: { Authorization: 'Bearer ' + token, 'X-Feed-Privacy': '1' } };
}
