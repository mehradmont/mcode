# آموزش Mcode

زبان Mcode تقریباً مثل یک متن ساده خوانده می‌شود و به برنامه‌های کوچک و سریع ویندوز تبدیل می‌شود. کنار هر نمونه دکمه‌ی **امتحان کن** را بزن تا اجرا شود و بتوانی تغییرش بدهی.

## اولین برنامه

```mcode
say "سلام دنیا!"
let name = "سارا"
say "خوشحالم {name}. شش ضرب در هفت می‌شود {6 * 7}."
```

دستور `say` یک خط چاپ می‌کند. هر چیزی که داخل `{ }` در متن باشد حساب می‌شود. توضیح‌ها با `#` شروع می‌شوند. نه نقطه‌ویرگول لازم است و نه آکولاد؛ هر بلوک فقط ۴ فاصله جلوتر نوشته می‌شود.

## مقدارها و متغیرها

```mcode
let pi = 3.14159       # let: هیچ‌وقت عوض نمی‌شود
var score = 10         # var: قابل تغییر است
score += 5
count = 3              # نام ساده هم مثل var است
let big = 1_000_000
let ready = true
say score, count, big, ready
say 7 / 2, 7 // 2, 7 % 2, 2 ** 10
```

| نوع | نمونه |
|---|---|
| `int` عدد صحیح | `5`، `-3`، `1_000` |
| `float` عدد اعشاری | `3.14`، `1e6` |
| `text` متن | `"سلام {name}"`، `'بدون محاسبه'` |
| `bool` درست یا غلط | `true`، `false` |
| `[int]` لیست | `[1, 2, 3]` |
| `{text: int}` نقشه | `{"a": 1}` |
| `{int}` مجموعه | `{1, 2, 3}` |
| `(int, text)` چندتایی | `(1, "a")` |
| `text?` شاید خالی | متن یا `none` |

نوع‌ها خودکار تشخیص داده می‌شوند و فقط هر جا خواستی می‌نویسی: `let ages: {text: int} = {}`.

برای تبدیل: `int("42")`، `float("1.5")`، `text(99)`. اگر ممکن است متن عدد نباشد، `"abc".to_int()` به‌جای خطا `none` می‌دهد.

## متن

```mcode
let s = "Mcode is fun"
say s.length(), s.upper(), s.replace("fun", "fast")
say s.words(), s.split(" ").reverse().join(" ")
say s.starts_with("Mc"), "fun" in s, s[0], s.slice(0, 5)
let price = 1234.5
say "{price:.2} | {price:,.1} | {7:03}"
let long = """
    متن
    چند خطی
    """
say long
```

بعد از `:` شکل نمایش می‌آید: `.2` تعداد رقم اعشار، `,` جداکننده‌ی هزارگان، `03` صفر جلوی عدد، `>8` و `<8` پهنا.

## انتخاب

```mcode
let age = 20
if age < 13
    say "کودک"
else if age < 18
    say "نوجوان"
else
    say "بزرگسال"

let ticket = if age < 18 then 5 else 10
say ticket

let day = 6
match day
    6, 7 -> say "آخر هفته"
    1..5 -> say "روز کاری"
    else -> say "؟"
```

شرط‌ها با `and`، `or` و `not` ترکیب می‌شوند. برای مقایسه: `==`، `!=`، `<`، `<=`، `>`، `>=`.

## تکرار

```mcode
for i in 1..3
    say i
for i in 0..<10 by 5
    say "step {i}"
for name in ["علی", "سارا"]
    say "سلام {name}"
for i, name in ["a", "b"]
    say i, name
var n = 3
while n > 0
    n -= 1
repeat 2
    say "دوباره"
```

`1..3` خود ۳ را هم دارد ولی `0..<3` قبل از ۳ می‌ایستد. `break` از حلقه بیرون می‌رود و `continue` سراغ دور بعد.

## لیست، نقشه و مجموعه

```mcode
let nums = [5, 2, 9]
nums.add(4)
say nums.sort(), nums.sum(), nums.max(), nums[0], nums[-1]
say nums.map(n -> n * 10), nums.filter(n -> n > 4)
let squares = [n * n for n in 1..5 if n != 3]
say squares

let ages = {"علی": 30, "سارا": 25}
ages["رضا"] = 41
for name, age in ages
    say name, age
say ages.get("هیچکس") or 0, "علی" in ages

let seen = {1, 2}
seen.add(2)
say seen.length()
```

`n -> n * 10` یک تابع کوچک است. تابعی که یک تابع می‌گیرد می‌تواند یک بلوک هم بگیرد: `button.on_click() do`.

## تابع

```mcode
func area(width: float, height: float = 1.0) -> float
    return width * height

func double(x) = x * 2

say area(3, 4), area(5), area(height: 2, width: 8)
say double(4), double("ab")

func apply(n: int, change: (int) -> int) -> int = change(n)
say apply(5, x -> x + 1)
```

پارامتر می‌تواند مقدار پیش‌فرض داشته باشد و هنگام صدا زدن می‌توانی نامش را بنویسی. پارامتری که نوع ندارد هر نوع مناسبی را قبول می‌کند.

## نوع‌های خودت

```mcode
type Account
    owner: text
    balance = 0
    func deposit(amount: int)
        my.balance += amount
    func to_text() -> text = "{my.owner}: {my.balance}"

let a = Account("سارا")
a.deposit(50)
say a, a.balance

type Point(x: int, y: int)
    func plus(o: Point) -> Point = Point(my.x + o.x, my.y + o.y)
say Point(1, 2) + Point(3, 4)
```

`my.field` یعنی فیلد همین مقدار و `me` یعنی خود مقدار. تابع‌هایی با نام `plus`، `minus`، `times`، `compare` و `equals` عملگرهای `+ - * < ==` را به نوع تو اضافه می‌کنند. نام‌هایی که با `_` شروع شوند خصوصی‌اند.

## یکی از چند حالت: choice

```mcode
choice Result
    Ok(value: int)
    Problem(why: text)
    Waiting

func describe(r: Result) -> text = match r
    Ok(v) -> "got {v}"
    Problem(why) -> "failed: {why}"
    Waiting -> "please wait"

say describe(Ok(5)), describe(Problem("no network")), describe(Waiting)
```

کامپایلر بررسی می‌کند که `match` همه‌ی حالت‌ها را داشته باشد.

## شاید خالی: none

```mcode
func find_age(name: text) -> int?
    return if name == "علی" then 30 else none

let age = find_age("زهرا")
if age != none
    say "سال بعد: {age + 1}"
else
    say "نامعلوم"
say find_age("زهرا") or 18
say find_age("علی")! + 1
```

فقط نوعی که `?` دارد می‌تواند `none` باشد و کامپایلر مجبورت می‌کند بررسی‌اش کنی. `or` جایگزین می‌دهد و `!` یعنی «مطمئنم».

## خطاها

```mcode
func divide(a: int, b: int) -> int
    if b == 0
        fail error("تقسیم بر صفر ممکن نیست", kind: "math")
    return a // b

try
    say divide(6, 0)
catch e
    say "مشکل: {e.message}"
finally
    say "پایان"
```

## تست

```mcode
func is_even(n: int) = n % 2 == 0

test "even numbers"
    assert is_even(4)
    assert not is_even(7)
```

با F6 تست‌های فایل اجرا می‌شوند. کدی که پایین آخرین تست باشد در آن حالت اجرا نمی‌شود؛ پس `app.run()` را آخر فایل بگذار.

## اینترفیس و افزودن تابع به نوع‌ها

```mcode
interface Shape
    func area() -> float

type Square(side: float)
    func area() -> float = my.side ** 2
type Circle(r: float)
    func area() -> float = 3.14159 * my.r ** 2

let shapes: [Shape] = [Square(2), Circle(1)]
say shapes.map(s -> s.area()).sum()

extend int
    func minutes() -> int = me * 60
say 5.minutes()
```

## چند فایل

تابع‌های کمکی را در فایل `helpers.mcode` کنار برنامه‌ات بگذار و بنویس `use helpers`؛ بعد `helpers.name()` را صدا بزن. کتابخانه‌ها هم همین‌طورند: `use math` و بعد `math.sqrt(2)`.

## فایل، JSON و زمان

```mcode
use files
use json
use time

files.write("note.txt", "شیر یادت نرود")
say files.read("note.txt")

type Song
    title: text
    year: int
let song: Song = json.parse('{"title": "Morning", "year": 1999}')
say song.title, json.write(song)
say time.now().format("yyyy-MM-dd HH:mm")
```

خواندن یک صفحه‌ی وب فقط یک خط است: `http.get("https://example.com").text()` (با `use http`).

چیزهایی که هنگام اجرا بعد از نام برنامه نوشته شوند در `args()` هستند و کتابخانه‌ی `cli` از آن‌ها گزینه‌هایی با راهنمای خودکار می‌سازد.

## فارسی و تاریخ شمسی

```mcode
use persian
use jalali

let today = jalali.today()
say today.persian()
say today.add_days(10).format("yyyy/MM/dd")
say persian.words(1405), persian.number(1250000)
```

## انجام همزمان کارها

```mcode
use parallel
use time

func slow(n: int) -> int
    time.sleep(0.2)
    return n * n

say parallel.map([1, 2, 3, 4], slow)
let task = parallel.start(() -> slow(9))
say "در حال کار..."
say task.wait()
```

اگر چند کار همزمان یک متغیر را عوض می‌کنند از قفل استفاده کن: `lock.use(() -> total += 1)`.

## یک پنجره

```mcode
use gui

let w = gui.window("سلام", 360, 220, rtl: true)
w.title("اسمت چیست؟")
let name = w.input()
let answer = w.label()
w.button("سلام کن") do
    answer.set_text("سلام {name.text()}!")
w.run()
```

بخش‌های دیگر: `checkbox`، `choice`، `list`، `table`، `text_area`، `slider`، `progress`، `canvas`، منو و پنجره‌های انتخاب فایل. `w.row()` چیزها را کنار هم می‌گذارد.

## برنامه‌ی وب

```mcode
use web

let app = web.app()
app.get("/", _ -> "سلام از Mcode")
app.get("/hello/:name") do req
    return web.json({"hello": req.param("name")})
app.run(8080)
```

اجرا کن و روی آدرس در خروجی کلیک کن. کتابخانه‌ی `live` صفحه‌هایی می‌سازد که بدون جاوااسکریپت به کلیک جواب می‌دهند و `database` داده‌ها را در یک فایل نگه می‌دارد. نمونه‌ی «fullstack todo» همه را با هم نشان می‌دهد.

## ساختن فایل exe

دکمه‌ی **ساخت فایل exe** (کلید F7) را بزن. یک فایل کوچک می‌گیری که روی هر ویندوز ۶۴ بیتی و بدون نصب Mcode اجرا می‌شود. اگر `icon.ico` کنار برنامه باشد، آیکون آن می‌شود. در ترمینال: `mcode build main.mcode -o MyApp.exe`.

## اگر زبان دیگری بلدی

| آنجا | در Mcode |
|---|---|
| `print(x)` | `say x` |
| `input("? ")` | `ask("? ")` |
| `def f(x):` | `func f(x)` |
| `class` / `struct` | `type` |
| `enum` | `choice` |
| `self.x` / `this.x` | `my.x` |
| `elif` | `else if` |
| `a if c else b` / `c ? a : b` | `if c then a else b` |
| `&&`، `\|\|`، `!` | `and`، `or`، `not` |
| `null`، `None` | `none` |
| `raise` / `throw` | `fail error("...")` |
| `len(x)` | `x.length()` |
| `x.append(1)` | `x.add(1)` |
