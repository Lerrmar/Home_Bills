import tempfile
import unittest
import zipfile
from pathlib import Path
from verify_release import validate_stage, verify_zip, digest, verify_installed

def fake_pe():
    b=bytearray(128)
    b[:2]=b'MZ'
    b[60]=64
    b[64:70]=b'PE\0\0\x64\x86'
    return bytes(b)

def fixture():
    exe=fake_pe()
    return {"HomeBills.exe":exe,"README.md":b"synthetic",
            "SHA256SUMS.txt":(digest(exe)+"  HomeBills.exe\n").encode(),
            "licenses/Test-LICENSE":b"synthetic license"}

class ReleaseTests(unittest.TestCase):
    def test_stage(self):
        f=fixture()
        validate_stage(f)
        for extra in ("receipt.pdf","licenses/private.zip","licenses/notes.txt"):
            with self.assertRaises(ValueError):
                validate_stage({**f,extra:b"not permitted"})
        with self.assertRaises(ValueError):
            validate_stage({**f,"README.md":b"%PDF-1.7"})

    def test_zip(self):
        with tempfile.TemporaryDirectory() as d:
            f=fixture();p=Path(d)/"portable.zip"
            for extra in (None,"../README.md","readme.md","extra.txt"):
                with zipfile.ZipFile(p,"w") as z:
                    for n,b in f.items():z.writestr(n,b)
                    if extra:z.writestr(extra,b"not permitted")
                if extra:
                    with self.assertRaises(ValueError):verify_zip(p,f)
                else:verify_zip(p,f)

    def test_installed(self):
        with tempfile.TemporaryDirectory() as d:
            p=Path(d);stage=p/"stage";target=p/"target"
            f=fixture()
            for folder,files in ((stage,f),(target,{**{n:b for n,b in f.items() if n!="SHA256SUMS.txt"},
                            "unins000.exe":fake_pe(),"unins000.dat":b"synthetic"})):
                for n,b in files.items():
                    dest=folder/n;dest.parent.mkdir(parents=True,exist_ok=True);dest.write_bytes(b)
            verify_installed(stage,target)
            (target/"README.md").write_bytes(b"changed")
            with self.assertRaises(ValueError):verify_installed(stage,target)

if __name__ == "__main__":
    unittest.main()
