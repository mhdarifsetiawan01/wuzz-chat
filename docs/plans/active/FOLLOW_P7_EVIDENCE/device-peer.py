#!/usr/bin/env python3
"""Two synthetic peers for the fixed localhost device fixture; never output credentials."""
import base64
import json
from pathlib import Path
import secrets
import sys
import time
import urllib.error
import urllib.request
import uuid

from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.hazmat.primitives import hashes
from cryptography.hazmat.primitives.kdf.hkdf import HKDF
from cryptography.hazmat.primitives.ciphers.aead import AESGCM
from websockets.sync.client import connect

ROOT = Path('/tmp/wuzz-follow-p7-device')
BASE = 'http://127.0.0.1:18085'
PRIVATE = json.loads((ROOT / 'private.json').read_text())
TOKEN_DEVICES = {}

def request(path, method='GET', body=None, token=None):
    assert path.startswith('/api/') and '://' not in path
    headers = {'Content-Type': 'application/json'}
    if token in TOKEN_DEVICES: headers['X-Device-ID'] = TOKEN_DEVICES[token]
    if token:
        headers['Authorization'] = 'Bearer ' + token
    req = urllib.request.Request(BASE + path, data=None if body is None else json.dumps(body).encode(), method=method, headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=10) as res:
            raw = res.read()
            return res.status, json.loads(raw) if raw else None
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read())

def b64url(b):
    return base64.urlsafe_b64encode(b).decode().rstrip('=')

sessions = {}
for name in ('p7peer', 'p7legacy'):
    status, data = request('/api/auth/login', 'POST', {'username': name, 'password': PRIVATE['password'], 'device_id': 'p7-cli-' + name, 'platform': 'web'})
    assert status == 200, ('login', status)
    key = ec.generate_private_key(ec.SECP256R1())
    public = key.public_key().public_numbers()
    jwk = {'kty': 'EC', 'crv': 'P-256', 'x': b64url(public.x.to_bytes(32, 'big')), 'y': b64url(public.y.to_bytes(32, 'big')), 'ext': True}
    token = data['token']
    device = 'p7-cli-' + name
    TOKEN_DEVICES[token] = device
    upload = {'public_key': json.dumps(jwk, separators=(',', ':')), 'device_id': device}
    status, _ = request('/api/users/public-key', 'PUT', upload, token)
    if status == 409:
        status, _ = request('/api/users/public-key/reset', 'POST', {**upload, 'password': PRIVATE['password']}, token)
    assert status == 200, ('public key', status)
    sessions[name] = {'id': data['user']['id'], 'token': token, 'key': key, 'device': device}

phone_status, phone = request('/api/users/profile?username=p7phone', token=sessions['p7peer']['token'])
assert phone_status == 200
phone_id = phone['id']
peer = sessions['p7peer']

def websocket():
    return connect('ws://127.0.0.1:18085/ws?device_id=' + peer['device'], origin='http://127.0.0.1:18085', additional_headers={'Authorization': 'Bearer ' + peer['token']}, proxy=None, open_timeout=5, close_timeout=1)

ws = websocket()

def crypto(room):
    _, profile = request('/api/users/public-key?id=' + phone_id, token=peer['token'])
    raw = profile.get('public_key')
    jwk = json.loads(raw) if isinstance(raw, str) else raw
    def integer(v):
        return int.from_bytes(base64.urlsafe_b64decode(v + '=' * (-len(v) % 4)), 'big')
    public = ec.EllipticCurvePublicNumbers(integer(jwk['x']), integer(jwk['y']), ec.SECP256R1()).public_key()
    shared = peer['key'].exchange(ec.ECDH(), public)
    return HKDF(algorithm=hashes.SHA256(), length=32, salt=room.encode(), info=b'wuzz-chat-e2ee-aes-v1').derive(shared)

def events(seconds=1):
    out = []
    until = time.monotonic() + seconds
    while time.monotonic() < until:
        try:
            m = json.loads(ws.recv(timeout=min(.2, max(.01, until-time.monotonic()))))
        except TimeoutError:
            continue
        item = {k: m[k] for k in ('type', 'room', 'id', 'request_id', 'status', 'code') if k in m}
        if m.get('type') == 'message' and m.get('content', '').startswith('e2ee:v1:'):
            _, _, iv, content = m['content'].split(':', 3)
            plain = AESGCM(crypto(m['room'])).decrypt(base64.b64decode(iv), base64.b64decode(content), None).decode()
            item['synthetic_message'] = plain if plain.startswith('P7_') else '[omitted]'
        out.append(item)
    return out

print(json.dumps({'ready': True, 'phone_id': phone_id, 'peer_id': peer['id'], 'legacy_id': sessions['p7legacy']['id']}), flush=True)
for line in sys.stdin:
    try:
        cmd = json.loads(line)
        op = cmd['op']
        if op == 'api':
            allowed = ('/api/follows/', '/api/connections/', '/api/calls/', '/api/conversations', '/api/messages', '/api/users/profile', '/api/auth/me/contact-privacy')
            assert cmd['path'].startswith(allowed)
            session = sessions[cmd.get('as', 'p7peer')]
            status, body = request(cmd['path'], cmd.get('method', 'GET'), cmd.get('body'), session['token'])
            result = {'status': status, 'body': body}
        elif op == 'events':
            result = events(cmd.get('seconds', 1))
        elif op == 'join':
            ws.send(json.dumps({'type': 'join', 'room': cmd['room']})); result = events()
        elif op == 'send':
            room = cmd['room']; iv = secrets.token_bytes(12)
            content = 'e2ee:v1:' + base64.b64encode(iv).decode() + ':' + base64.b64encode(AESGCM(crypto(room)).encrypt(iv, cmd['text'].encode(), None)).decode()
            ident = 'p7-' + str(uuid.uuid4())
            ws.send(json.dumps({'type': 'message', 'room': room, 'id': ident, 'request_id': ident, 'content': content}))
            result = {'id': ident, 'events': events()}
        elif op == 'offer':
            ident = 'p7-offer-' + str(uuid.uuid4())
            ws.send(json.dumps({'type': 'call_offer', 'room': cmd['room'], 'id': ident, 'to': phone_id, 'sdp': 'v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=P7 QA\r\nt=0 0\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\na=rtpmap:111 opus/48000/2\r\n'}))
            result = {'id': ident, 'events': events()}
        elif op == 'reconnect':
            ws.close(); ws = websocket(); result = {'connected': True}
        elif op == 'quit':
            ws.close(); print(json.dumps({'quit': True}), flush=True); break
        else:
            raise ValueError('unknown command')
        print(json.dumps(result), flush=True)
    except Exception as e:
        print(json.dumps({'error_type': type(e).__name__}), flush=True)
