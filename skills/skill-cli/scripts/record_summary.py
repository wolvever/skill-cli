"""Read bounded OpenAPI pages and report a count without exposing the records."""

import argparse

from workflow import SkillCLI, StepError, add_cli_options, report


def run(cli, max_pages, max_items):
    operation = "recordsapi.listRecords"
    data = cli.pages(operation, {}, max_pages=max_pages, max_items=max_items)
    items = data.get("items")
    pages = data.get("pages")
    if not isinstance(items, list) or type(pages) is not int:
        raise StepError(operation, "UNEXPECTED_RESULT", "inspect_contract")
    return {"records": len(items), "pages": pages}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    add_cli_options(parser)
    parser.add_argument("--max-pages", type=int, default=3)
    parser.add_argument("--max-items", type=int, default=10)
    options = parser.parse_args()
    client = SkillCLI(binary=options.cli, conf=options.conf, profile=options.profile)
    raise SystemExit(report(lambda: run(client, options.max_pages, options.max_items)))
