# TicketDesk
A synthetic SQLite-backed multi-tenant ticket SaaS service core, no HTTP or UI. Python standard library only. Run `python3 -m unittest discover -s tests -v`. Store(path) supports create(tenant,title) -> id, list(tenant) -> list of dicts (id,title,closed), close(tenant,id) -> bool, shutdown(). Starter is intentionally incomplete; do not deploy.
