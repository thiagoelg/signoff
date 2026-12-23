from dataclasses import dataclass
from datetime import date, timedelta
from decimal import Decimal


@dataclass(frozen=True)
class Statement:
    reference: str
    amount: Decimal
    booked: date


@dataclass(frozen=True)
class Invoice:
    number: str
    total: Decimal
    due: date


GRACE = timedelta(days=10)


def reconcile(statements: list[Statement], invoices: list[Invoice]) -> dict[Statement, Invoice]:
    by_number = {invoice.number: invoice for invoice in invoices}
    matches = {}
    for statement in statements:
        invoice = by_number.get(statement.reference) or closest(statement, invoices)
        if invoice:
            matches[statement] = invoice
    return matches


def closest(statement: Statement, invoices: list[Invoice]) -> Invoice | None:
    candidates = [
        invoice
        for invoice in invoices
        if invoice.total == statement.amount and abs(invoice.due - statement.booked) <= GRACE
    ]
    return candidates[0] if len(candidates) == 1 else None
