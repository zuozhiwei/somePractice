#!/usr/bin/env python3
"""Pull one published course job at a time. The container receives no platform credentials."""
import hashlib
import json
import os
import re
import subprocess
import tempfile
import time
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlsplit
from urllib.request import Request, build_opener, HTTPRedirectHandler

RULES = "web-fullstack-basics-2026-12"
ENVIRONMENT = "course-linux-dec2026"
SOURCE_LIMIT = 16 * 1024 * 1024


class NoRedirects(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def platform():
    origin = os.environ["SKILLTREE_GRADER_ORIGIN"].rstrip("/")
    parsed = urlsplit(origin)
    if parsed.path or parsed.query or parsed.fragment or parsed.username or (
        parsed.scheme != "https" and not (parsed.scheme == "http" and parsed.hostname in ("localhost", "127.0.0.1", "::1"))
    ):
        raise SystemExit("SKILLTREE_GRADER_ORIGIN must be the trusted HTTPS origin")
    token = os.environ["SKILLTREE_GRADER_TOKEN"]
    if len(token) < 32:
        raise SystemExit("SKILLTREE_GRADER_TOKEN is too short")
    opener = build_opener(NoRedirects())

    def call(path, method="GET", body=None, lease=None, binary=False):
        headers = {"Authorization": "Bearer " + token}
        if body is not None:
            headers["Content-Type"] = "application/json"
            body = json.dumps(body, ensure_ascii=False).encode()
        if lease:
            headers["X-Assessment-Lease"] = lease
        req = Request(origin + path, data=body, headers=headers, method=method)
        with opener.open(req, timeout=45) as res:
            if res.status == 204:
                return None
            data = res.read((SOURCE_LIMIT if binary else 65536) + 1)
        if binary:
            if len(data) > SOURCE_LIMIT:
                raise ValueError("artifact too large")
            return data
        return json.loads(data).get("data")

    return call


def verify_engine(image):
    if os.geteuid() == 0:
        raise SystemExit("Use a dedicated account with a rootless Docker service")
    info = json.loads(subprocess.check_output(["docker", "info", "--format", "{{json .}}"], timeout=8))
    if not any("name=rootless" in option for option in info.get("SecurityOptions") or []):
        raise SystemExit("The configured Docker engine is not rootless")
    if not info.get("MemoryLimit") or not info.get("PidsLimit") or not info.get("CPUQuota"):
        raise SystemExit("The rootless engine must enforce memory, process and CPU limits")
    subprocess.run(["docker", "image", "inspect", image], stdout=subprocess.DEVNULL, check=True, timeout=10)


def blocked(evidence):
    return {"nodes": [{"status": "ENVIRONMENT_BLOCKED", "evidence": evidence} for _ in range(3)],
            "environment": ENVIRONMENT}


def run_in_container(claim, archive, image):
    run_id = claim["id"]
    if not re.fullmatch(r"[0-9a-f]{32}", run_id) or not 1 <= claim["number"] <= 33:
        return blocked("任务不在已部署的验收规则中")
    if not re.fullmatch(r"[0-9a-f]{64}", claim["digest"]) or hashlib.sha256(archive).hexdigest() != claim["digest"]:
        return blocked("平台下载的源码摘要不匹配，请重新上传")
    if claim["ruleVersion"] != RULES:
        return blocked("验收器的规则版本需升级")
    html = claim["number"] == 1 and claim.get("artifactName", "").lower() == "index.html"
    job = json.dumps({"id": run_id, "number": claim["number"], "expected": claim.get("expected") or {}, "html": html},
                     ensure_ascii=False)
    container = "skilltree-check-" + run_id
    with tempfile.TemporaryDirectory(prefix="skilltree-grader-") as tmp:
        path = Path(tmp) / "submission.zip"
        path.write_bytes(archive)
        try:
            result = subprocess.run([
                "docker", "run", "--rm", "--name", container, "--pull=never", "--init",
                "--network=none", "--read-only", "--pids-limit=192", "--cpus=1.5", "--memory=1536m",
                "--memory-swap=1536m", "--shm-size=128m", "--security-opt=no-new-privileges:true",
                "--cap-drop=ALL", "--cap-add=CHOWN", "--cap-add=SETUID", "--cap-add=SETGID",
                "--cap-add=KILL", "--cap-add=DAC_OVERRIDE",
                "--tmpfs=/tmp:rw,nodev,nosuid,size=256m", "--tmpfs=/work:rw,nodev,nosuid,size=640m,mode=0755",
                "--mount", f"type=bind,src={path},dst=/input/submission.zip,readonly",
                "--env", "COURSE_JOB=" + job, image,
            ], stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, timeout=210)
            if result.returncode != 0 or len(result.stdout) > 24576:
                return blocked("隔离环境未能完成验收。可重试或交教师复核")
            report = json.loads(result.stdout)
            if len(report.get("nodes", [])) != 3:
                return blocked("隔离环境返回了无效报告")
            return report
        except subprocess.TimeoutExpired:
            return blocked("隔离验收超过运行时限。可重试或交教师复核")
        except (ValueError, OSError):
            return blocked("隔离验收器暂不可用")
        finally:
            subprocess.run(["docker", "rm", "-f", container], stdout=subprocess.DEVNULL,
                           stderr=subprocess.DEVNULL, timeout=10, check=False)


def main():
    call = platform()
    image = os.environ.get("SKILLTREE_GRADER_IMAGE", "skilltree-course-grader:2026-12")
    verify_engine(image)
    while True:
        try:
            claim = call("/api/runner/claim", "POST", {})
            if not claim:
                time.sleep(3)
                continue
            lease = claim["lease"]
            if not re.fullmatch(r"[0-9a-f]{32}", claim["id"]):
                raise ValueError("invalid attempt id")
            prefix = "/api/runner/attempts/" + claim["id"]
            try:
                archive = call(prefix + "/artifact", lease=lease, binary=True)
                report = run_in_container(claim, archive, image)
            except (OSError, ValueError, subprocess.SubprocessError):
                report = blocked("无法读取本次作品或启动隔离环境")
            report.update({"digest": claim["digest"], "ruleVersion": claim["ruleVersion"]})
            call(prefix + "/report", "POST", report, lease=lease)
            print("finished", claim["id"], "T%02d" % claim["number"], flush=True)
        except HTTPError as error:
            print("platform status", error.code, flush=True)
            time.sleep(5)
        except (OSError, ValueError, KeyError):
            print("platform connection interrupted", flush=True)
            time.sleep(5)


if __name__ == "__main__":
    main()
