# Stage 16: a revenue page with withdrawals

Asked for by the user on 2026-12-26: a revenue system like Modrinth's, with its page. The two pictures showed
a total with its parts by date, a withdrawal in two steps, and a list of transactions.

## Decisions

- **Only real numbers.** The page shows settled months from the ledger. A running month has no estimate,
  because no ad network is connected that could give one.
- **A settled month can be withdrawn 60 days after it ended.** Until then the ad network can correct its
  numbers and an administrator can reverse the settlement.
- **A withdrawal is a ledger transaction** of the kind `payout`, booked when it is asked for: the account of
  the creator goes down, `payouts` and, for the fee, `platform` go up. Refusing or cancelling books the
  opposite. One lock per person and an ID chosen by the page keep two requests from spending the same money.
- **A person sends the money.** No payment provider is connected. An administrator sends it elsewhere and
  records the reference, or refuses with a reason; the creator reads either one and is told in the inbox.
- **Every method is off** after installing: PayPal, USDC on Polygon, gift card, charity. An administrator sets
  the fee, the lowest fee and the least amount of each. While all are off, the page says that withdrawals are
  not open. The rewards terms still have open points for a lawyer (age, countries, taxes, unclaimed balances);
  the page for administrators says so.
- **Two-factor is required** to withdraw, not to look.
- **The address is kept only until the decision**, then only a shortened form of it. Deleting the account
  cancels open withdrawals and removes that form too; the ledger keeps its rows.
- **The country is asked only for gift cards**; the other methods do not need it.
- **A project that moderators hide earns nothing** for months settled meanwhile: its part stays with the
  platform. One that its owner deleted still earns for the time it was public. If a block is lifted, the
  settlement can be reversed and booked again.

## Tasks

- [x] A revenue: balance by date, withdrawals, methods, erasure; notification; catalog leaves hidden projects out
- [x] B web: revenue page, withdraw dialog, transactions, page for administrators, sample data
- [x] C tests in a browser, `deploy/e2e/revenue.sh`, docs, changelog
