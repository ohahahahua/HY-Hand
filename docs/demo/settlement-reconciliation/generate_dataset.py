"""Generate fictional transaction exports for the settlement demo."""

import argparse
import csv
import json
from datetime import date, timedelta
from pathlib import Path


START, AS_OF = date(2026, 11, 1), date(2026, 12, 3)
STORES = (("US-DEMO", "USD", 12), ("EU-DEMO", "EUR", 10), ("UK-DEMO", "GBP", 11))


def write_rows(path, rows):
    with path.open("w", newline="", encoding="utf-8-sig") as file:
        writer = csv.DictWriter(file, fieldnames=list(rows[0]))
        writer.writeheader()
        writer.writerows(rows)


def build_records():
    orders, refunds, entries, payouts, bank, expected = [], [], [], [], [], []
    blocked_batches, pending_batches = [], []

    def flag(code, shop, batch, record, currency, delta=""):
        expected.append(dict(code=code, shop_id=shop, batch_id=batch, evidence_key=record,
                             currency=currency, delta_minor=delta))

    for store_index, (shop, currency, fee_pct) in enumerate(STORES):
        for day in range(1, 31):
            sold = START + timedelta(days=day - 1)
            settled, due = sold + timedelta(days=2), sold + timedelta(days=5)
            batch = f"{shop}-B{day:02d}"
            batch_entries = []
            for number in range(1, 41):
                order = f"{shop}-D{day:02d}-{number:03d}"
                entry_id = f"SET-{order}"
                gross = 2_400 + (day * 173 + number * 719 + store_index * 233) % 15_000
                fee = (gross * fee_pct + 50) // 100
                refund = (gross * 20 + 50) // 100 if number % 10 == 0 else 0
                orders.append(dict(order_id=order, shop_id=shop, expected_batch_id=batch,
                                   sale_date=sold, currency=currency, gross_minor=gross))
                if refund:
                    refunds.append(dict(refund_id=f"REF-{order}", order_id=order, shop_id=shop,
                                        currency=currency, refund_minor=refund, refund_date=sold + timedelta(days=1)))
                entry = dict(settlement_id=entry_id, batch_id=batch, shop_id=shop, order_id=order,
                             settlement_date=settled, currency=currency, gross_minor=gross,
                             fee_minor=fee, refund_minor=refund)
                case = (shop, day, number)
                if case == ("US-DEMO", 4, 11):
                    flag("ORDER_UNSETTLED", shop, batch, order, currency)
                    blocked_batches.append(batch)
                    continue
                if case == ("UK-DEMO", 8, 3):
                    entry["currency"] = "EUR"
                    flag("CURRENCY_MISMATCH", shop, batch, entry_id, currency)
                    blocked_batches.append(batch)
                if case == ("EU-DEMO", 12, 6):
                    entry["fee_minor"] += 65
                    flag("FEE_MISMATCH", shop, batch, entry_id, currency, 65)
                if case == ("UK-DEMO", 14, 20):
                    entry["refund_minor"] = 0
                    flag("REFUND_MISSING", shop, batch, f"REF-{order}", currency, -refund)
                if case == ("US-DEMO", 16, 3):
                    entry["gross_minor"] -= 200
                    flag("GROSS_MISMATCH", shop, batch, entry_id, currency, -200)
                batch_entries.append(entry)
                if case == ("EU-DEMO", 6, 8):
                    batch_entries.append(entry.copy())
                    flag("DUPLICATE_SETTLEMENT", shop, batch, entry_id, currency)
                    blocked_batches.append(batch)

            if (shop, day) == ("US-DEMO", 10):
                batch_entries.append(dict(settlement_id="SET-ORPHAN-001", batch_id=batch, shop_id=shop,
                                          order_id="ORDER-NOT-IN-EXPORT", settlement_date=settled,
                                          currency=currency, gross_minor=5400, fee_minor=648, refund_minor=0))
                flag("ORPHAN_SETTLEMENT", shop, batch, "SET-ORPHAN-001", currency)
                blocked_batches.append(batch)
            entries.extend(batch_entries)
            unique = {row["settlement_id"]: row for row in batch_entries}
            payout = sum(row["gross_minor"] - row["fee_minor"] - row["refund_minor"] for row in unique.values())
            payouts.append(dict(batch_id=batch, shop_id=shop, currency=currency, settlement_date=settled,
                                expected_bank_date=due, reported_payout_minor=payout))
            if due > AS_OF:
                pending_batches.append(batch)
                continue
            if (shop, day) == ("UK-DEMO", 20):
                flag("PAYOUT_OVERDUE", shop, batch, batch, currency)
                continue
            credit = dict(bank_id=f"BANK-{batch}", reference=batch, shop_id=shop,
                          booked_date=due, currency=currency, amount_minor=payout)
            if (shop, day) == ("EU-DEMO", 18):
                credit["amount_minor"] -= 250
                flag("PAYOUT_SHORT", shop, batch, credit["bank_id"], currency, -250)
            if (shop, day) == ("UK-DEMO", 24):
                first = payout // 2
                bank.append(dict(credit, bank_id=credit["bank_id"] + "-A", amount_minor=first))
                bank.append(dict(credit, bank_id=credit["bank_id"] + "-B", amount_minor=payout - first))
            else:
                bank.append(credit)
            if (shop, day) == ("US-DEMO", 22):
                bank.append(credit.copy())
                flag("DUPLICATE_BANK_CREDIT", shop, batch, credit["bank_id"], currency)

    bank.append(dict(bank_id="BANK-UNMATCHED-001", reference="NO-PAYOUT-001",
                     shop_id="EU-DEMO", booked_date=AS_OF, currency="EUR", amount_minor=54321))
    flag("UNMATCHED_BANK_CREDIT", "EU-DEMO", "", "BANK-UNMATCHED-001", "EUR")
    files = {"orders.csv": orders, "refunds.csv": refunds, "settlements.csv": entries,
             "payouts.csv": payouts, "bank_credits.csv": bank}
    return files, expected, blocked_batches, pending_batches


def generate(output):
    data_dir, validation_dir = output / "data", output / "validation"
    data_dir.mkdir(parents=True, exist_ok=True)
    validation_dir.mkdir(parents=True, exist_ok=True)
    files, expected, blocked_batches, pending_batches = build_records()
    for name, rows in files.items():
        write_rows(data_dir / name, rows)
    write_rows(validation_dir / "expected_flags.csv", expected)
    summary = {
        "as_of": AS_OF.isoformat(), "rows": {name: len(rows) for name, rows in files.items()},
        "exception_count": len(expected), "blocked_batches": sorted(blocked_batches),
        "not_yet_due_batches": sorted(pending_batches), "matched_split_batch": "UK-DEMO-B24",
    }
    (validation_dir / "expected_summary.json").write_text(
        json.dumps(summary, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )
    return summary


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", nargs="?", type=Path, default=Path(__file__).parent)
    args = parser.parse_args()
    print(json.dumps(generate(args.output), ensure_ascii=False, indent=2))
