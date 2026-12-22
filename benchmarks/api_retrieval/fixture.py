"""Deterministic API-inspired operation corpus and independently written queries."""

from dataclasses import dataclass
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parent
SIZES = (10, 100, 1_000, 10_000, 100_000)


@dataclass(frozen=True, slots=True)
class Tool:
    id: str
    action: str
    resource: str
    method: str
    path: str
    inputs: str
    output: str
    description: str
    synthetic: bool = False

    @property
    def vendor(self):
        return self.id.split(".", 1)[0]


@dataclass(frozen=True, slots=True)
class Query:
    index: int
    split: str
    family: str
    text: str
    accepted: tuple

    @property
    def chinese(self):
        return bool(re.search("[一-鿿]", self.text))


def lines(name):
    return [line.split("|") for line in (ROOT / name).read_text(encoding="utf-8").splitlines()
            if line and not line.startswith("#")]


def operations():
    return [Tool(*line) for line in lines("operations.psv")]


def queries():
    return [Query(i, split, family, text, tuple(filter(None, accepted.split(","))))
            for i, (split, family, text, accepted) in enumerate(lines("queries.psv"))]


# These are different API resources in adjacent domains. Their names and
# descriptions intentionally reuse action verbs and media words.
RESOURCES = (
    ("issue_template", "issue template", "issue triage and repository work items"),
    ("code_index", "code index", "source code symbol search and indexing"),
    ("pull_policy", "pull request rule", "pull requests and branch review"),
    ("workflow_template", "workflow template", "workflow scheduling and execution history"),
    ("text_job_template", "text model job template", "text generation and prompt evaluation"),
    ("model_rollout", "model rollout policy", "model availability and deployment status"),
    ("token_budget", "token budget", "model input and output usage"),
    ("image_preset", "image render preset", "image generation and thumbnail settings"),
    ("image_review", "image review result", "still image inspection and prompt moderation"),
    ("video_preset", "video project preset", "video generation and clip rendering"),
    ("video_render_ledger", "video render ledger", "video job status and output tracking"),
    ("video_subtitle_asset", "video subtitle asset", "video files and subtitle export"),
    ("music_license", "music license entry", "music generation and composer rights"),
    ("music_playlist_manifest", "playlist import manifest", "music tracks and playlist imports"),
    ("speech_voice_preset", "voice preset", "speech synthesis and narrated audio"),
    ("transcript_config", "transcript settings", "speech transcription and transcript export"),
    ("message_template", "chat message template", "Slack and Feishu message drafting"),
    ("channel_archive", "channel archive summary", "conversation history and message search"),
    ("task_rule", "task assignment rule", "task tracking and work item assignment"),
    ("tasklist_template", "task list template", "task list creation and routing"),
    ("document_template", "document template", "workspace document creation and export"),
    ("page_layout", "page layout", "Notion page templates and properties"),
    ("database_manifest", "database import manifest", "data source rows and database imports"),
    ("file_cache", "file cache record", "file synchronization and archive storage"),
    ("permission_audit", "permission audit record", "Drive file permissions and access logs"),
    ("event_template", "calendar event template", "event invitations and schedules"),
    ("billing_statement", "billing statement", "invoice and refund records"),
    ("crm_contact_list", "CRM contact list", "customer records and account opportunities"),
    ("log_export_task", "log export task", "monitoring and incident reports"),
    ("shipment_plan", "shipment plan", "logistics and warehouse inventory"),
    ("moderation_report", "moderation report", "text and media content review"),
    ("vector_collection", "vector collection", "embedding storage and retrieval"),
)
ACTIONS = (
    ("create", "POST", "Create", "v1", "name workspace_id draft"),
    ("list", "GET", "List", "v2", "page cursor sort"),
    ("search", "GET", "Search", "v1", "query limit filter"),
    ("get", "GET", "Get", "v3", "record_id workspace_id"),
    ("update", "PATCH", "Update", "v2", "record_id patch revision"),
    ("delete", "DELETE", "Delete", "v1", "record_id confirm"),
    ("export", "POST", "Export", "v2", "format record_ids"),
    ("status", "GET", "Check status of", "v3", "record_id request_id"),
)
CONTEXTS = ("regional", "archived", "staging", "enterprise", "research", "partner", "preview",
            "scheduled", "monthly", "custodian", "batch", "shared")


def code(i):
    letters = "abcdefghijklmnpqrtuvwxyz"
    x = (i * 5087 + 271) % (len(letters) ** 5)
    out = ""
    for _ in range(5):
        x, k = divmod(x, len(letters))
        out = letters[k] + out
    return out


def background(i):
    resource, name, theme = RESOURCES[i % len(RESOURCES)]
    action, method, verb, release, inputs = ACTIONS[(i // len(RESOURCES) + i) % len(ACTIONS)]
    context = CONTEXTS[(i // 17 + i) % len(CONTEXTS)]
    vendor = f"fabric{(i * 71) % 257:03d}"
    qualifier = code(i)
    signature = f"{action}_{resource}_{context}_{qualifier}"
    path = f"/{release}/workspaces/{{workspace_id}}/{resource}/{qualifier}"
    if action in {"get", "update", "delete", "status"}:
        path += "/{record_id}"
    about = f"{verb} {context} {name} records for {theme}. Scope {qualifier} applies to the named workspace."
    return Tool(f"{vendor}.{signature}", action, resource, method, path, inputs, f"{name} record", about, True)


def corpus(size):
    curated = operations()[:size]
    return sorted(curated + [background(i) for i in range(size - len(curated))], key=lambda t: t.id)


def selected_queries(size):
    """Keep the core comparison fixed and add more provider operations at 100."""
    ids = {t.id for t in operations()[:size]}
    selected = []
    for q in queries():
        if size < 100 and q.split == "hold":
            continue
        active = tuple(tool for tool in q.accepted if tool in ids)
        if q.accepted and not active:
            continue
        selected.append(Query(q.index, q.split, q.family, q.text, active))
    return selected


def verify_fixture():
    docs, qs = operations(), queries()
    ids = {t.id for t in docs}
    assert len(ids) == len(docs)
    assert all(x in ids for q in qs for x in q.accepted)
    assert all(len(corpus(n)) == n for n in SIZES[:3])
    assert len({t.id for t in corpus(SIZES[-1])}) == SIZES[-1]
    assert all(q.accepted for q in selected_queries(10) if q.family != "negative")
