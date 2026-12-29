# TenderClock — Govt-Tender Deadline & EMD Vault

A free, single-binary tool for small contractors bidding Indian government e-tenders. It keeps every live tender in one place, drives each bid's documents to **ready**, respects the **time of day** a tender closes, and runs the **30-day earnest-money-deposit (EMD) refund clock** after the result so a deposit is never left unchased.

It runs on your own machine, serves a small web interface from the binary itself, and stores everything in one local JSON file. It makes **no outbound network call of any kind** — no account, no telemetry, no portal connection — and **no bid document is ever uploaded**.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free, offline tools for micro and small businesses in India and the Philippines.

## What it does

Small contractors juggle many live tenders across GeM, CPWD, the state PWD and municipal portals. Two failures quietly cost money: a submission window that closes at a stated minute while you are looking at a different tender, and an EMD that nobody chases back after the award. TenderClock watches both.

- **This week** — one screen of what closes in the next 7 days, the pre-bid meetings in that window, and everything waiting on a decision or a chase. A missing closing date, an unrecorded result and an unreturned deposit each surface on their own line; the "all quiet" message shows only when every list is truly empty.
- **Closing-time aware deadlines** — a tender closes at a stated minute, so TenderClock counts down to that instant and marks it *closed* once it passes. No closing time recorded → "check the portal", never a guess. The pre-bid meeting is a separate clock.
- **Bid-readiness checklist** per tender — *ready to submit* means every document ticked, the EMD in place, and the tender still open. An empty checklist is never "ready".
- **EMD vault** — every deposit, its instrument and amount, its refund clock from the result date to the 30th day after award, and whether it has come back.

## Who it's for

Small contractors and suppliers bidding Indian government e-tenders — GeM, the Central Public Procurement Portal, CPWD, state PWD and municipal / ULB portals — without a dedicated tender cell.

## The named rules it implements

Every statutory figure is a default you can edit in the tool, because a works contract, a state PWD tender and a municipal tender each set their own, and the notice-inviting-tender governs. The figures below are the central-government goods-tender position.

| Figure | Default | Rule | Source (verified) |
|---|---|---|---|
| Bid security (EMD) band | 2%–5% of estimated value | General Financial Rules 2017, rule 170 | [GFR 2017 (CGA)](https://cga.nic.in/writereaddata/file/GFR2017.pdf), as restated by [OM F.1/2/2022-PPD, 1 Apr 2022](https://icar.org.in/sites/default/files/Circulars/Amendment-to-General-Financial-Rules.pdf) |
| MSE / startup EMD exemption | user-set flag | GFR 2017 rule 170 (exemption on proof; medium enterprises not exempt) | same as above |
| Refund to unsuccessful bidder | by the 30th day after award; 30 days from first-stage result in two-stage bids | GFR 2017 rule 170 as amended by OM F.1/2/2022-PPD | [OM F.1/2/2022-PPD, 1 Apr 2022](https://icar.org.in/sites/default/files/Circulars/Amendment-to-General-Financial-Rules.pdf) |

Figures confirmed against the Open MSME `law_check` for this tool (verified 22 December 2026). **Performance security (GFR rule 171) and state / works-contract EMD rules are not settled here**, so they are not shipped as figures — set the band and the refund period from your own tender.

What the tool deliberately does **not** do: it never computes what your EMD "should" be (it only flags an amount outside the band), never decides your exemption eligibility (that rests on your Udyam / DPIIT registration), never makes a bid compliant, and never guarantees a refund — it reminds you and shows the rule it reminds you against.

## Install & run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
go build -o tenderclock-govt-tender-deadline-emd .
./tenderclock-govt-tender-deadline-emd
# or: go run .
# different port / data file:
./tenderclock-govt-tender-deadline-emd -addr 127.0.0.1:8137 -data ~/tenders.json
# tests:
go test ./...
```

Then open <http://127.0.0.1:8080/>. It binds to loopback only.

## Scope and accuracy (what it does NOT do)

- **It is a planning aid, not a bidding service.** It submits nothing, is connected to no portal, and knows only what you type in. A tender you did not add cannot appear; a date typed wrongly stays wrong.
- **Money** is held as integer paise and shown in rupees; arithmetic never uses binary floats. Typed amounts accept plain, Indian (`1,00,00,000`) and international (`1,000,000`) grouping and are refused if malformed — a comma is never silently stripped.
- **Statutory figures** are central-government defaults; read your own tender and set the band, the refund period and the exemption yourself.
- **The closing time matters.** Without a recorded closing time the tool cannot tell you a tender is still open on its closing day — it says so rather than guess.
- **No cross-device sync.** The data file lives on one machine; copy it to back it up. An empty or damaged file is refused, not opened as empty.
- **CSV import** does not carry checklist ticks; an imported tender comes in with no checklist.
- It is not legal advice.

MIT licensed. Your register stays on your machine.
