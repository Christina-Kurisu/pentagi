"""Bounded private inputs and durable owned installation files."""
import fcntl
import json
import os
from pathlib import Path
import stat

from release import canonical, sha


def private_bytes(path, maximum=65536):
    path = Path(path)
    assert path.is_absolute(), 'absolute private path required'
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    try:
        info = os.fstat(fd)
        assert stat.S_ISREG(info.st_mode) and info.st_uid == os.getuid() and info.st_nlink == 1 and info.st_mode & 0o077 == 0 and info.st_size <= maximum, 'private file refused'
        raw = os.read(fd, maximum + 1)
        assert len(raw) <= maximum, 'private budget'
        return raw
    finally:
        os.close(fd)


def strict(path, maximum=65536):
    def pairs(items):
        result = {}
        for name, value in items:
            assert name not in result, 'duplicate configuration field'
            result[name] = value
        return result
    return json.loads(private_bytes(path, maximum), object_pairs_hook=pairs, parse_constant=lambda _: (_ for _ in ()).throw(ValueError('nonfinite JSON')))


def public_certificate(path):
    path = Path(path); assert path.is_absolute()
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    try:
        info = os.fstat(fd)
        assert stat.S_ISREG(info.st_mode) and info.st_uid == os.getuid() and info.st_nlink == 1 and not info.st_mode & 0o022 and info.st_size <= 65536, 'public certificate refused'
        raw = os.read(fd, 65537)
        assert len(raw) <= 65536 and b'PRIVATE KEY' not in raw, 'private material in public certificate'
        return raw
    finally:
        os.close(fd)


def directory(path):
    path = Path(path)
    assert path.is_absolute(), 'absolute private directory required'
    path.mkdir(mode=0o700, parents=True, exist_ok=True)
    info = path.lstat()
    assert stat.S_ISDIR(info.st_mode) and info.st_uid == os.getuid() and stat.S_IMODE(info.st_mode) == 0o700, 'private directory refused'
    return path


def write(path, value):
    path = Path(path); directory(path.parent)
    temporary = path.with_name(path.name + '.new')
    fd = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    try:
        raw = canonical(value) + b'\n'; count = 0
        while count < len(raw):
            count += os.write(fd, raw[count:])
        os.fsync(fd)
    finally:
        os.close(fd)
    os.replace(temporary, path)
    fd = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


class Lock:
    def __init__(self, root):
        self.path = directory(root) / 'adoption.lock'

    def __enter__(self):
        self.fd = os.open(self.path, os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
        info = os.fstat(self.fd)
        assert info.st_uid == os.getuid() and stat.S_IMODE(info.st_mode) == 0o600 and info.st_nlink == 1
        fcntl.flock(self.fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        return self

    def __exit__(self, *_):
        os.close(self.fd)
