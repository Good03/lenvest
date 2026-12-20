# Lenvest

Lenvest is a read-only portfolio tracker for the terminal. The demo combines fictional IBKR and T-Investments accounts so you can explore the interface without broker credentials.

## Run

Requires Go 1.26 or newer. From the project directory, run `go run ./cmd/lenvest` for the demo or `go build ./cmd/lenvest` for a standalone executable.

- `1`–`3` open Overview, Positions, and History. `Tab` switches views.
- `c` cycles the reporting currency between EUR, USD, and RUB.
- Use the arrow keys or Page Up and Page Down to scroll, `r` to refresh, and `q` to quit.

For an existing T-Investments account, add `TINVEST_TOKEN=<your-read-only-token>` to `.env` in the project directory. A nonempty `TINVEST_TOKEN` environment variable takes precedence. Run the following from the project directory:

```powershell
go run ./cmd/lenvest -source tinvest
```

Use `-source tinvest-sandbox` for an existing sandbox account. Lenvest lists open, accessible accounts and reads their portfolios over TLS gRPC. Overview totals, account balances, and position prices use the selected reporting currency. Live conversion uses dated [Bank of Russia reference rates](https://www.cbr.ru/eng/currency_base/daily/). If a rate is unavailable, the original amount stays visible and a partial portfolio total is labeled.

The History chart plots portfolio values at the time of each refresh, including the first load. Each point uses the reference rates saved with that snapshot. Lenvest stores live history locally in `lenvest-history.sqlite` in the data directory, which is the working directory unless you pass `-data-dir` or set `LENVEST_DATA_DIR`. The `.env` file is read from the same directory. Sandbox history uses `lenvest-history-sandbox.sqlite`. The chart displays the latest 120 saved snapshots, with two convertible snapshots needed to draw the plot. The demo uses fictional rates and history.

Lenvest embeds the Russian Trusted Root CA for the T-Investments TLS connection. T-Bank documents this requirement in its [connection guide](https://developer.tbank.ru/invest/intro/developer/network). The bundled [certificate](https://crt.sh/?id=6316640888) has SHA-256 fingerprint `D26D2D0231B7C39F92CC738512BA54103519E4405D68B5BD703E9788CA8ECF31`.

## Command line

Running `lenvest` with no command opens the interactive dashboard. These commands print once and exit, so you can use them in scripts and scheduled tasks:

| Command | Output |
| --- | --- |
| `lenvest summary` | Portfolio value, unrealized P/L and account totals |
| `lenvest positions [-account <id or name>]` | Holdings with quantity, price, average price and P/L |
| `lenvest history [-limit 120]` | Saved portfolio values, read from the history file without contacting brokers |
| `lenvest record` | Fetches the portfolio once and saves it to history |

Every command accepts `-source`, `-ibkr-port`, `-ibkr-client-id` and `-data-dir`. The commands that print also accept `-currency EUR|USD|RUB` and `-format text|json`. JSON amounts are strings, so they keep full decimal precision.

```powershell
.\lenvest.exe summary -source combined -ibkr-port 4001 -currency USD
.\lenvest.exe positions -source tinvest -format json
```

The exit code is 0 on success and 1 on an error. It is 2 when the output is incomplete, such as when one broker, the exchange rates or the history file was unavailable. Warnings go to standard error.

## HTTP API

`lenvest serve` starts a read-only JSON API for scripts and bots, such as a Telegram bot. Set `LENVEST_API_TOKEN` to a random string of at least 16 characters, in the environment or in `.env` in the data directory. Clients send it as `Authorization: Bearer <token>`.

```powershell
.\lenvest.exe serve -source combined -ibkr-port 4001
curl -H "Authorization: Bearer $env:LENVEST_API_TOKEN" "http://127.0.0.1:8080/v1/summary?currency=USD"
```

| Route | Returns |
| --- | --- |
| `GET /v1/health` | Status and last refresh time, no token needed |
| `GET /v1/summary` | Total, unrealized P/L, account totals |
| `GET /v1/accounts` | Accounts and their totals |
| `GET /v1/positions?account=` | Holdings |
| `GET /v1/history?limit=` | Saved values, read from the history file |
| `POST /v1/refresh` | Fresh data now, bypassing the cache |

Every data route takes `?currency=EUR|USD|RUB`. The full contract is in [api/openapi.yaml](api/openapi.yaml).

The server listens on `127.0.0.1:8080` by default (`-addr`). Keep it on localhost, or behind a private network such as Tailscale, because it serves your portfolio. Responses are cached for `-cache-ttl` (default 1m). The server refreshes and saves a history snapshot every `-record-every` (default 1h), whether or not clients call it. Its default IBKR client ID is 2, so it can run next to the dashboard.

## Interactive Brokers

Sign in to IB Gateway on the same machine and leave it running. In the Gateway API settings, enable read-only access and check the socket port. Lenvest connects to `127.0.0.1` using the TWS socket API. IBKR credentials stay in Gateway.

```powershell
.\lenvest.exe -source ibkr
# For an authenticated live Gateway session on the default port
.\lenvest.exe -source ibkr -ibkr-port 4001
# To show IBKR and T-Investments together
.\lenvest.exe -source combined -ibkr-port 4001
```

The default port is 4002 for IB Gateway paper trading. For TWS, set the configured socket port, usually 7497 for paper or 7496 for live. Use `-ibkr-client-id` if another application uses the default ID of 1. Combined mode uses the T-Investments token and the selected IBKR session. History files for IBKR and combined mode are separate for each source and port. Lenvest reads the account's net liquidation value and the positions and prices reported by IBKR. In combined mode, if one broker cannot be reached, Lenvest still shows the other one, labels the total as partial, and names the missing broker in the status line. Partial totals are not saved to history.

## Analytics

Overview shows the estimated unrealized gain or loss across open stock and ETF positions in the selected reporting currency. Positions shows the estimate per holding. T-Investments supplies the current position yield. For IBKR, Lenvest estimates the gain from the reported quote, average cost per share, and signed quantity. The combined result excludes realized gains, dividends, and cash flows. A subtotal is marked partial if some positions have missing values or rates.

Green marks positive unrealized P/L and red marks negative unrealized P/L. The arrow beside a quote compares the instrument's price with its most recent earlier saved quote in the same native currency. Live positions need two successful refreshes after this update to show movement for the first time. Older portfolio history remains readable.
