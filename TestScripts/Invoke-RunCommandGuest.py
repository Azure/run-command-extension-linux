"""CustomScript-only installation, Go unit tests, and diagnostic collection."""

import fnmatch
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
import time
import urllib.request
import xml.etree.ElementTree as ET
import zipfile

AGENT = Path("/var/lib/waagent")
HANDLERS = ("Microsoft.CPlat.Core.RunCommandLinux", "Microsoft.Compute.CPlat.Core.RunCommandLinux")
MARKER = Path("/var/lib/action-runcommand-local-validation.json")
REPORT = Path("/var/lib/action-runcommand-validation-results.json")
LOG_DIRECTORY = Path("/var/log/azure/run-command")
DATA = AGENT / "run-command"


def digest(path):
    value = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            value.update(chunk)
    return value.hexdigest()


def active_directory():
    directories = sorted(
        directory for handler in HANDLERS for directory in AGENT.glob(handler + "-*")
        if directory.is_dir()
    )
    states = {
        directory: (directory / "config/HandlerState").read_text().strip()
        if (directory / "config/HandlerState").is_file() else None
        for directory in directories
    }
    inventory = ", ".join(directory.name + " (state=" + str(states[directory]) + ")"
                          for directory in directories) or "none"

    def checked(directory):
        if states[directory] not in (None, "Enabled"):
            raise RuntimeError("Selected handler is not enabled: " + inventory)
        if not (directory / "bin/run-command-extension").is_file():
            raise RuntimeError("Selected handler has no binary: " + inventory)
        return directory

    enabled = [directory for directory in directories if states[directory] == "Enabled"]
    if len(enabled) > 1:
        raise RuntimeError("Multiple enabled action RunCommand handlers: " + inventory)
    if enabled:
        return checked(enabled[0])
    configurations = sorted(AGENT.glob("ExtensionsConfig*.xml"),
                            key=lambda path: path.stat().st_mtime, reverse=True)
    for path in configurations[:1]:
        references = {
            (element.attrib["name"], element.attrib["version"])
            for element in ET.parse(path).getroot().iter()
            if element.tag.rsplit("}", 1)[-1] == "Plugin"
            and element.attrib.get("name") in HANDLERS and "version" in element.attrib
        }
        if len(references) == 1:
            handler, version = references.pop()
            directory = AGENT / (handler + "-" + version)
            if directory not in directories:
                raise RuntimeError("Agent references missing handler " + str(directory) + ": " + inventory)
            return checked(directory)
        if references:
            raise RuntimeError("Ambiguous agent configuration: " + inventory)
    candidates = [directory for directory in directories if states[directory] is None]
    if len(candidates) != 1:
        raise RuntimeError("Cannot identify the active action RunCommand handler: " + inventory)
    return checked(candidates[0])


def verify(config):
    installed = json.loads(MARKER.read_text())
    directory = active_directory()
    if installed["directory"] != str(directory) or installed["hashes"] != config["hashes"]:
        raise RuntimeError("Active handler or installation marker changed after replacement")
    for name in ("run-command-extension", "run-command-shim"):
        destination = directory / "bin" / name
        if digest(destination) != config["hashes"][name]:
            raise RuntimeError("Installed local bits changed: " + name)
        if destination.stat().st_mode & 0o777 != 0o755 or destination.stat().st_uid != 0:
            raise RuntimeError("Installed bits have incorrect ownership or permissions: " + name)
    print("Verified local extension and shim hashes in " + str(directory), flush=True)
    return directory


def install(config):
    directory = active_directory()
    for name, expected in config["hashes"].items():
        if digest(Path(name)) != expected:
            raise RuntimeError("Downloaded checksum mismatch: " + name)
    for name in ("run-command-extension", "run-command-shim"):
        destination = directory / "bin" / name
        staged = destination.with_name(destination.name + ".validation-new")
        with Path(name).open("rb") as source, staged.open("wb") as target:
            shutil.copyfileobj(source, target)
            target.flush()
            os.fsync(target.fileno())
        os.chown(staged, 0, 0)
        staged.chmod(0o755)
        os.replace(staged, destination)
    MARKER.write_text(json.dumps({"directory": str(directory), "hashes": config["hashes"]}))
    MARKER.chmod(0o600)
    verify(config)


def record(report, name, body, selectors):
    if not any(fnmatch.fnmatchcase(name, selector) for selector in selectors):
        report["results"].append({"Name": name, "State": "Skipped", "Reason": "Excluded by -Test selector"})
        return
    started = time.monotonic()
    result = {"Name": name, "State": "Failed", "Error": None}
    try:
        body()
        result["State"] = "Passed"
    except (AssertionError, OSError, ValueError, RuntimeError, subprocess.SubprocessError) as error:
        result["Error"] = str(error)
    result["Seconds"] = round(time.monotonic() - started, 3)
    report["results"].append(result)
    print(result["State"].upper() + " " + name + (": " + result["Error"] if result["Error"] else ""), flush=True)


def check(condition, message):
    if not condition:
        raise AssertionError(message)


def run_go_tests(root, report, selectors):
    # These legacy tests require external/shared-key storage, not action RunCommand.
    excluded = ("Test_blobDownload_fails_badCreds", "Test_blobDownload_fails_urlNotFound",
                "Test_blobDownload_actualBlob")
    for name in excluded:
        report["results"].append({"Name": "go-download/" + name, "State": "Skipped",
                                  "Reason": "External/shared-key storage dependency; not used by this harness"})
    root.chmod(0o755)
    executables = sorted(root.rglob("tests"))
    check(bool(executables), "No compiled Go unit tests were downloaded")
    for executable in executables:
        directory = executable.parent
        executable.chmod(0o755)
        os.chown(directory, 65534, 65534)
        directory.chmod(0o755)
        name = "go-" + directory.name

        def body(directory=directory, executable=executable, name=name):
            environment = dict(os.environ, AZURE_STORAGE_ACCOUNT="", AZURE_STORAGE_ACCESS_KEY="")
            result = subprocess.run(
                [str(executable), "-test.v", "-test.timeout=90s",
                 "-test.skip=^(" + "|".join(excluded) + ")$",
                 "-test.coverprofile=" + str(directory / "coverage.out")],
                cwd=directory, env=environment, text=True, stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT, timeout=105, user=65534, group=65534,
            )
            (directory / "output.txt").write_text(result.stdout)
            coverage = re.search(r"coverage: ([0-9.]+% of statements)", result.stdout)
            if coverage:
                report["coverage"][directory.name] = coverage.group(1)
            for state, test_name in re.findall(r"--- (PASS|FAIL|SKIP): (\S+)", result.stdout):
                report["results"].append({"Name": name + "/" + test_name,
                                          "State": {"PASS": "Passed", "FAIL": "Failed", "SKIP": "Skipped"}[state]})
            check(result.returncode == 0, result.stdout)
            check(coverage is not None, "Test executable returned no coverage: " + name)
        record(report, name, body, selectors)


def run_unit_tests(config):
    report = {"results": [{"Name": "guest-harness-completion", "State": "Failed",
                          "Error": "Batched guest harness did not complete"}], "coverage": {},
              "guestScriptSha256": digest(Path(__file__).resolve())}
    REPORT.write_text(json.dumps(report))
    REPORT.chmod(0o600)
    selectors = config["tests"]
    verify(config)
    with tempfile.TemporaryDirectory(prefix="action-go-tests-") as temporary:
        root = Path(temporary)
        with zipfile.ZipFile("go-tests.zip") as archive:
            archive.extractall(root)
        run_go_tests(root, report, selectors)
        # Save Go output and coverage before the temporary directory is removed.
        with tarfile.open(LOG_DIRECTORY / "go-tests.tar.gz", "w:gz") as archive:
            for path in root.rglob("*"):
                if path.is_file() and path.name != "tests":
                    archive.add(path, arcname=str(path.relative_to(root)))
    report["results"][0].update(State="Passed", Error=None)
    REPORT.write_text(json.dumps(report))
    REPORT.chmod(0o600)


def upload(uri, path, content_type):
    request = urllib.request.Request(uri, data=path.read_bytes(), method="PUT",
                                     headers={"x-ms-blob-type": "BlockBlob", "Content-Type": content_type})
    with urllib.request.urlopen(request, timeout=120) as response:
        check(response.status == 201, "Diagnostic upload returned HTTP " + str(response.status))


def collect(config):
    report = json.loads(REPORT.read_text()) if REPORT.exists() else {
        "results": [{"Name": "guest-harness-completion", "State": "Failed",
                     "Error": "Guest harness did not produce a results report"}], "coverage": {}}
    record(report, "installed-local-bits", lambda: verify(config), ["*"])
    REPORT.write_text(json.dumps(report))
    REPORT.chmod(0o600)
    archive_path = Path("/var/tmp/action-runcommand-validation-logs.tar.gz")
    paths = [LOG_DIRECTORY, Path("/var/log/waagent.log"), MARKER, REPORT]
    paths.extend(DATA.glob("download/*/script.sh"))
    paths.extend(DATA.glob("download/*/stdout"))
    paths.extend(DATA.glob("download/*/stderr"))
    for handler in HANDLERS:
        paths.extend(AGENT.glob(handler + "-*/status"))
    with tarfile.open(archive_path, "w:gz") as archive:
        for path in paths:
            if path.exists():
                archive.add(path, arcname=str(path).lstrip("/"))
    upload(config["uploadUri"], archive_path, "application/gzip")
    upload(config["reportUri"], REPORT, "application/json")
    print("Uploaded test results and RunCommand diagnostics", flush=True)


def main():
    action = sys.argv[1]
    config = json.loads(Path(sys.argv[2]).read_text())
    if action == "install":
        install(config)
        LOG_DIRECTORY.mkdir(parents=True, exist_ok=True)
        run_unit_tests(config)
    elif action == "collect":
        collect(config)
    elif action == "verify":
        verify(config)
    else:
        raise ValueError("Unknown guest action: " + action)


if __name__ == "__main__":
    main()
