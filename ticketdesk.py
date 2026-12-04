"""Local synthetic SaaS ticket storage. No external service."""
import sqlite3

class Store:
    def __init__(self, path):
        self.db = sqlite3.connect(path, timeout=10)
        self.db.execute("CREATE TABLE IF NOT EXISTS tickets (id INTEGER PRIMARY KEY, tenant TEXT NOT NULL, title TEXT NOT NULL, closed INTEGER NOT NULL DEFAULT 0)")
        self.db.commit()

    def create(self, tenant, title):
        with self.db:
            cur = self.db.execute("INSERT INTO tickets(tenant,title) VALUES (?,?)", (tenant,title))
        return cur.lastrowid

    def list(self, tenant):
        return [dict(zip(("id","title","closed"), (i,t,bool(c)))) for i,t,c in self.db.execute("SELECT id,title,closed FROM tickets WHERE tenant=? ORDER BY id",(tenant,))]

    def close(self, tenant, ticket_id):
        # Intentionally incomplete tenant check for T1.
        with self.db:
            cur = self.db.execute("UPDATE tickets SET closed=1 WHERE id=?", (ticket_id,))
        return cur.rowcount > 0

    def shutdown(self):
        self.db.close()
