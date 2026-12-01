"""Keep actionable GitHub pull request discussion visible in YouTrack."""

import argparse
import json
import os
import re
import subprocess
import urllib.parse
import urllib.request

BASE = "https://infrastructure.youtrack.cloud"
REPO = "joshan-kana/vela"
CANONICAL = re.compile(
    r"https://infrastructure\.youtrack\.cloud/issue/(vela-[1-9][0-9]*)", re.IGNORECASE
)
TITLE = re.compile(r"^(vela-[1-9][0-9]*): ", re.IGNORECASE)
MARKER = "github-pr-activity:v1"


class GitHubNotFound(Exception):
    pass


def github(path):
    result = subprocess.run(
        ["gh", "api", "--method", "GET", f"repos/{REPO}/{path}"],
        capture_output=True,
        text=True,
        check=False,
    )
    if result.returncode:
        if "HTTP 404" in result.stderr:
            raise GitHubNotFound(path)
        raise RuntimeError("GitHub API request failed: " + result.stderr[:400])
    return json.loads(result.stdout)


def graph(query, number, cursor=None):
    args = [
        "gh",
        "api",
        "graphql",
        "-f",
        "query=" + query,
        "-F",
        "number=" + str(number),
    ]
    if cursor:
        args.extend(["-f", "cursor=" + cursor])
    return json.loads(subprocess.check_output(args))["data"]["repository"][
        "pullRequest"
    ]


def youtrack(path, method="GET", payload=None):
    data = json.dumps(payload).encode() if payload is not None else None
    request = urllib.request.Request(
        BASE + path,
        headers={
            "Authorization": "Bearer " + os.environ["YOUTRACK_TOKEN"],
            "Accept": "application/json",
            "Content-Type": "application/json",
        },
        data=data,
        method=method,
    )
    with urllib.request.urlopen(request, timeout=30) as response:
        return json.load(response)


def issue_for_pr(number):
    pr = github(f"pulls/{number}")
    if ((pr.get("head") or {}).get("repo") or {}).get("full_name") != REPO:
        return None
    match = CANONICAL.fullmatch((pr.get("body") or "").strip())
    title = TITLE.match(pr.get("title") or "")
    if not match or not title or title.group(1).lower() != match.group(1).lower():
        return None
    return match.group(1).lower()


def existing_comments(issue):
    comments = []
    offset = 0
    while True:
        query = urllib.parse.urlencode(
            {"fields": "id,text,deleted", "$top": 100, "$skip": offset}
        )
        page = youtrack(f"/api/issues/{issue}/comments?{query}")
        comments.extend(page)
        if len(page) < 100:
            return comments
        offset += len(page)


def marker(pr, kind, identifier):
    return f"<!-- {MARKER}:{REPO}:pr-{pr}:{kind}-{identifier} -->"


def update_comment(issue, source, text, comments):
    """Update one mirrored object; a stable source marker makes retries idempotent."""
    found = [item for item in comments if source in (item.get("text") or "")]
    if len(found) > 1:
        raise ValueError("Duplicate mirrored GitHub activity records")
    if found:
        current = found[0]
        if not text:
            if not current.get("deleted"):
                youtrack(
                    f"/api/issues/{issue}/comments/{current['id']}?fields=id",
                    "POST",
                    {"deleted": True},
                )
        elif current.get("text") != text or current.get("deleted"):
            youtrack(
                f"/api/issues/{issue}/comments/{current['id']}?fields=id",
                "POST",
                {"text": text, "deleted": False},
            )
    elif text:
        youtrack(f"/api/issues/{issue}/comments?fields=id", "POST", {"text": text})


def original_comment(event, pr, kind):
    item = event.get("comment") if kind == "conversation" else event.get("review")
    if not item or not item.get("id"):
        raise ValueError("Missing comment/review ID in event")
    source = marker(pr, kind, item["id"])
    author = item.get("user") or {}
    if author.get("type") == "Bot" or (author.get("login") or "").endswith("[bot]"):
        return source, None
    if event.get("action") == "deleted":
        return source, None
    if kind == "conversation":
        try:
            current = github(f"issues/comments/{item['id']}")
        except GitHubNotFound:
            return (
                source,
                None,
            )  # Deleted before a create/edit event could be processed.
        state = "PR discussion"
    else:
        current = github(f"pulls/{pr}/reviews/{item['id']}")
        state = {
            "APPROVED": "Approved",
            "CHANGES_REQUESTED": "Changes requested",
            "DISMISSED": "Review dismissed",
            "COMMENTED": "Review comment",
        }.get(current.get("state", "").upper(), "Review")
    author = current.get("user") or author
    if author.get("type") == "Bot" or (author.get("login") or "").endswith("[bot]"):
        return source, None
    body = (current.get("body") or "").strip().replace("@", "@\u200b")
    if not body and kind == "conversation":
        return source, None
    if not body and state == "Review comment":
        return source, None
    url = current.get("html_url") or f"https://github.com/{REPO}/pull/{pr}"
    caption = (
        f"**[{state} on PR #{pr}]({url})** by "
        f"[{author.get('login', 'unknown')}](https://github.com/{author.get('login', 'unknown')})"
    )
    if current.get("created_at"):
        caption += f" · {current['created_at']}"
    return source, caption + ("\n\n" + body if body else "") + "\n\n" + source


THREADS_QUERY = """query($number:Int!,$cursor:String){
  repository(owner:"joshan-kana",name:"vela"){
    pullRequest(number:$number){
      reviewThreads(first:100,after:$cursor){
        nodes{isResolved comments(first:1){nodes{url}}}
        pageInfo{hasNextPage endCursor}
      }
    }
  }
}"""


def thread_summary(pr):
    count = unresolved = 0
    links = []
    cursor = None
    while True:
        result = graph(THREADS_QUERY, pr, cursor)["reviewThreads"]
        for thread in result["nodes"]:
            count += 1
            if not thread["isResolved"]:
                unresolved += 1
                if len(links) < 5:
                    comments = thread.get("comments") or {}
                    nodes = comments.get("nodes") or []
                    if nodes:
                        links.append(nodes[0]["url"])
        if not result["pageInfo"]["hasNextPage"]:
            break
        cursor = result["pageInfo"]["endCursor"]
    if not count:
        return None
    summary = (
        f"**[Inline review discussions on PR #{pr}]"
        f"(https://github.com/{REPO}/pull/{pr}/files)**\n\n"
        f"{unresolved} unresolved of {count} threads at the last review event. "
        "Resolve and reply on GitHub; thread details are not duplicated here."
    )
    if links:
        summary += "\n\nOpen threads: " + ", ".join(
            f"[#{i}]({url})" for i, url in enumerate(links, 1)
        )
    return summary + "\n\n" + marker(pr, "threads", 0)


def sync_threads(issue, number, comments):
    update_comment(
        issue, marker(number, "threads", 0), thread_summary(number), comments
    )


def handle(event_name, event):
    if event_name == "issue_comment":
        if "pull_request" not in (event.get("issue") or {}):
            return
        number = event["issue"]["number"]
        kind = "conversation"
    elif event_name in ("pull_request_review", "pull_request_review_comment"):
        number = event["pull_request"]["number"]
        kind = "review" if event_name == "pull_request_review" else "threads"
    else:
        raise ValueError("Unsupported GitHub event")

    issue = issue_for_pr(number)
    if not issue:
        return
    comments = existing_comments(issue)
    if kind in ("conversation", "review"):
        source, text = original_comment(event, number, kind)
        update_comment(issue, source, text, comments)
    else:
        sync_threads(issue, number, comments)
        return
    if kind == "review":
        sync_threads(issue, number, existing_comments(issue))


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--event", required=True)
    parser.add_argument("--payload", required=True)
    args = parser.parse_args()
    if os.environ.get("GITHUB_REPOSITORY") != REPO or not os.environ.get(
        "YOUTRACK_TOKEN"
    ):
        raise SystemExit("Expected repository and YouTrack credentials are required")
    with open(args.payload, encoding="utf-8") as source:
        handle(args.event, json.load(source))
