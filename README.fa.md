# موتور نودشماری NCT در Go

این پروژه یک پکیج Go و یک برنامهٔ محلی برای استفاده از همان پکیج از زبان‌های دیگر دارد. ورودی کندل‌های OHLC به ترتیب نمودار و خروجی فهرست مرتب نودهای صعودی و نزولی است. قیمت‌های نود، شمارهٔ نود، اندیس‌ها و زمان‌های پیوت و اصلاح در خروجی‌اند.

| حالت | مرجع | خروجی |
| --- | --- | --- |
| `node` | `node.pine` و کتابخانهٔ `Lib_NCT/1` | نودهای صعودی و نزولی، با محاسبهٔ خطی یا لگاریتمی و سیمتری قابل تنظیم |
| `complex` | `complex.pine` و کتابخانهٔ `nLib_Range_ex_2_developer/10` | نودها، موقعیت‌ها، رویدادهای TP/SL/FR و آمار نمایشی Pine |

فایل‌های مرجع در [pinescript](pinescript) قرار دارند و از پوشهٔ هم‌نام پروژهٔ `NCT2` کپی شده‌اند. کتابخانهٔ `Lib_NCT/1` اثر xzbnm نیز از متن `NCT2/nct_script_original.md` استخراج شده و در همان پوشه است. `complex` همان ترتیب بررسی فروش و خرید و همان امکان ثبت دو رویداد خروج در یک کندل را حفظ می‌کند. آمار آن وضعیت شبیه‌سازی تاریخی Pine است.

## استفاده به‌عنوان پکیج Go

در پروژهٔ مصرف‌کننده، تا زمانی که کتابخانه منتشر نشده، مسیر محلی را در `go.mod` قرار دهید.

```go
require hamgit.ir/hamed19/nct-go-engine v0.0.0
replace hamgit.ir/hamed19/nct-go-engine => ../nct-go-engine
```

```go
import (
    "context"

    nct "hamgit.ir/hamed19/nct-go-engine"
)

settings := nct.DefaultSettings(nct.NodeMode)
settings.EndTime = nil // شمارش تا انتهای نمودار
settings.StartPoint = 1000
settings.Logarithmic = true

latest, err := nct.Replay(context.Background(), bars, settings, nil)
```

برای دریافت وضعیت هر کندل، به جای پارامتر آخر `nil`، تابع `func(nct.Snapshot) error` بدهید. برای پردازش تک‌به‌تک، `nct.New(settings, lastBarIndex)` و سپس `Push(bar)` و `Snapshot()` را صدا بزنید. هر موتور یک نمودار با مرز تاریخی ثابت است. برای جابه‌جایی پنجره یا تغییر تنظیمات، آن پنجره را دوباره با `Replay` اجرا کنید. زمان‌ها Unix میلی‌ثانیه‌اند. کندل‌های رنج با زمان مساوی به همان ترتیب ورودی پردازش می‌شوند.

در حالت `node`، `EndTime` پیش‌فرض همان تاریخ پیش‌فرض Pine است. اگر پایان تعاملی نمی‌خواهید، مقدار را به `nil` تغییر دهید. بدون `EndTime` می‌توان نقطهٔ پایان را به‌صورت تعداد کندل از انتهای نمودار با `EndPoint` تعیین کرد. هر `Engine` باید از یک مسیر فراخوانی شود. موتورهای جدا را می‌توان هم‌زمان اجرا کرد.

## اجرا برای زبان‌های دیگر

```bash
go build -buildvcs=false -o nct-engine ./cmd/nct-engine
./nct-engine serve -addr 127.0.0.1:8080
```

```bash
curl -sS http://127.0.0.1:8080/v1/replay \
  -H 'Content-Type: application/json' \
  -d '{
    "mode": "node",
    "settings": {"end_time": null, "logarithmic": false},
    "bars": [
      {"time": 1000, "open": 100, "high": 101, "low": 99, "close": 100},
      {"time": 2000, "open": 100, "high": 104, "low": 100, "close": 103},
      {"time": 3000, "open": 103, "high": 103, "low": 101, "close": 102},
      {"time": 4000, "open": 102, "high": 106, "low": 102, "close": 105},
      {"time": 5000, "open": 105, "high": 105, "low": 103, "close": 104}
    ]
  }'
```

`GET /healthz` آماده بودن سرویس را گزارش می‌کند. تنظیمات JSON روی پیش‌فرض همان حالت اعمال می‌شوند. نام‌های همهٔ تنظیمات در [Settings](types.go) آمده‌اند. هر درخواست نمودار مستقل دارد. خروجی پیش‌فرض آخرین وضعیت به‌صورت JSON است. با `"trace": true` خروجی NDJSON است و هر خط یک وضعیت کندل دارد. اگر در پاسخ HTTP یک کندل دیرتر نامعتبر باشد، آخرین خط trace شیء `error` خواهد بود و کل درخواست باید ناقص محسوب شود. همان درخواست با `./nct-engine replay < request.json` روی stdin هم اجرا می‌شود. در CLI، وضعیت خروج غیرصفر یعنی trace کامل نیست.

## تطبیق با Pine

مرجع خود فایل Pine است که با کتابخانه‌های محلی در PineTS ۰٫۱۳٫۱ اجرا می‌شود. در تست فقط پیش‌فرض تنظیمات و ثبت وضعیت افزوده شده‌اند. با حالت `numeric_mode: "pinets"` گردکردن نمایشی همان نسخه بازپخش می‌شود. یک لاگ تاریخیِ مستقیم از TradingView نیز با حالت پیش‌فرض `tradingview` مستقل مقایسه شده است. این آزمون‌ها روی کندل‌های بسته‌شده‌اند. برابری اجرای لحظه‌ای داخل کندل باز و همهٔ رفتارهای عددی TradingView از آن‌ها نتیجه نمی‌شود.

```bash
go test -race ./...
go vet ./...
python3 parity/compare.py --output parity/results.json
python3 parity/native.py \
  ../expert/analysis/ex5lab/benchmarks/nct-native-tradingview-20261106/tradingview-original.csv \
  parity/native-results.json
python3 parity/archived.py \
  ../expert/analysis/ex5lab/queue/benchmarks/nct-pinets-matrix-20261106/run-01 \
  parity/archived-results.json
```

ماتریس تازه شامل ۶۰ اجرا و ۱۵۲٬۵۰۰ مقایسهٔ کندلی روی طلای ۱۰۰رنج، دادهٔ یک‌دقیقه‌ای و مسیر مصنوعی است. در حالت `node`، ۶۱٬۰۰۰ ردیف با جابه‌جایی زمان پایان، حالت لگاریتمی و سیمتری بررسی شد. در حالت `complex`، ۹۱٬۵۰۰ ردیف با پنجره‌ها، الگوها، فیلترهای اصلاح و نسبت، محدودهٔ قیمت، Reward و Free Risk مختلف مقایسه شد. شماره و اندیس نود دقیق و قیمت‌ها با تلورانس مطلق `1e-7` مقایسه شدند. لاگ مستقیم TradingView برای یک پنجرهٔ ۲٬۲۰۳ کندلی `complex`، هر پنج ورود و پنج خروج را هم تأیید کرد.

موتور `complex` با ۹۶ خروجی ذخیره‌شدهٔ دیگر PineTS در ۲۸۸٬۰۰۰ ردیف هم برابر بود. در این بررسی ردیف‌های مرجع از اجرای قبلی PineTS خوانده شدند.

ابزار تطبیق به‌طور پیش‌فرض Pineهای همین مخزن را می‌خواند. داده‌های آزمون و نسخهٔ نصب‌شدهٔ PineTS به‌طور پیش‌فرض در پروژهٔ کناری `expert` هستند و مسیرشان با `--fixtures` و `--pinets` قابل تغییر است. برای استفاده از یک نسخهٔ دیگر از فایل‌های Pine، مسیر پروژهٔ آن را با `--nct2` بدهید. [تطبیق تازه با PineTS](parity/results.json) · [تطبیق لاگ TradingView](parity/native-results.json) · [ماتریس خروجی‌های پیشین PineTS](parity/archived-results.json)

