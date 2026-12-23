from dataclasses import dataclass
from datetime import date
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


def reconcile(statements: list[Statement], invoices: list[Invoice]) -> dict[Statement, Invoice]:
    raise NotImplementedError
