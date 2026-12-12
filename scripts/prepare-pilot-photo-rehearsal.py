#!/usr/bin/env python3
"""Make a disposable Android source copy with scoped photo rehearsal trust."""

import argparse
from pathlib import Path
import shutil
import ssl
import tempfile


def replace_once(path: Path, old: str, new: str) -> None:
    content = path.read_text(encoding="utf-8")
    if content.count(old) != 1:
        raise ValueError(f"Expected Android source anchor changed in {path.name}")
    path.write_text(content.replace(old, new, 1), encoding="utf-8")


def configure_dns(path: Path, hosts: tuple[str, ...]) -> None:
    replace_once(
        path, "import java.net.Proxy",
        "import java.net.InetAddress\nimport java.net.Proxy\nimport okhttp3.Dns",
    )
    condition = " || ".join(f'name == "{host}"' for host in hosts)
    replace_once(path, "            proxy(Proxy.NO_PROXY)", f"""            proxy(Proxy.NO_PROXY)
            dns(Dns {{ name ->
                if ({condition}) {{
                    listOf(InetAddress.getByAddress(byteArrayOf(10, 0, 2, 2)))
                }} else Dns.SYSTEM.lookup(name)
            }})""")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("api_ca", type=Path, help="Local rehearsal API and Mailpit root certificate")
    parser.add_argument("media_ca", type=Path, help="Local media-store root certificate")
    parser.add_argument(
        "--map-style-failure", action="store_true",
        help="Give the copied Nearby map style malformed JSON to exercise the native loader",
    )
    args = parser.parse_args()
    roots = {
        "pilot_rehearsal_ca": args.api_ca.read_text(encoding="ascii"),
        "pilot_media_ca": args.media_ca.read_text(encoding="ascii"),
    }
    for certificate in roots.values():
        ssl.PEM_cert_to_DER_cert(certificate)

    repo = Path(__file__).resolve().parents[1]
    local = repo / ".local"
    local.mkdir(exist_ok=True)
    scratch = Path(tempfile.mkdtemp(prefix="android-photo-rehearsal-", dir=local)) / "mobile"
    shutil.copytree(
        repo / "mobile", scratch,
        ignore=shutil.ignore_patterns("build", ".gradle", ".kotlin", "local.properties"),
    )

    with (scratch / "gradle.properties").open("a", encoding="utf-8") as properties:
        properties.write("\nanimalSosPilotMapStyle=rehearsal\n")
    release = scratch / "androidApp/src/release"
    raw = release / "res/raw"
    xml = release / "res/xml"
    raw.mkdir(parents=True, exist_ok=True)
    xml.mkdir(parents=True, exist_ok=True)
    for name, certificate in roots.items():
        (raw / f"{name}.pem").write_text(certificate, encoding="ascii")
    (xml / "pilot_photo_rehearsal_tls.xml").write_text("""<network-security-config>
    <base-config cleartextTrafficPermitted="false" />
    <domain-config cleartextTrafficPermitted="false">
        <domain includeSubdomains="false">api.animalsos.test</domain>
        <domain includeSubdomains="false">10.0.2.2</domain>
        <trust-anchors><certificates src="@raw/pilot_rehearsal_ca" /></trust-anchors>
    </domain-config>
    <domain-config cleartextTrafficPermitted="false">
        <domain includeSubdomains="false">media-store</domain>
        <trust-anchors><certificates src="@raw/pilot_media_ca" /></trust-anchors>
    </domain-config>
</network-security-config>
""", encoding="utf-8")
    replace_once(
        release / "AndroidManifest.xml", "</manifest>",
        '    <application android:networkSecurityConfig="@xml/pilot_photo_rehearsal_tls" />\n</manifest>',
    )

    clients = scratch / "composeApp/src/androidMain/kotlin/animalsos"
    configure_dns(clients / "auth/AuthHttpClient.android.kt", ("api.animalsos.test",))
    configure_dns(clients / "media/MediaHttpClient.android.kt", ("api.animalsos.test", "media-store"))
    if args.map_style_failure:
        # Change only the embedded style data. The release still chooses its normal map modes.
        replace_once(
            scratch / "composeApp/src/commonMain/kotlin/animalsos/map/AnimalMap.kt",
            '"name": "Animal SOS DEMO",', '"name": ,',
        )
    print(scratch)


if __name__ == "__main__":
    main()
