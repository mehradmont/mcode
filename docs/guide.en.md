# Learn Mcode

Mcode reads almost like English and compiles to small, fast Windows programs. Press **Try it** next to any example to run it and change it.

## First program

```mcode
say "Hello, world!"
let name = "Sara"
say "Nice to meet you, {name}. 6 times 7 is {6 * 7}."
```

`say` prints a line. Anything inside `{ }` in a text is calculated. Comments start with `#`. There are no semicolons and no brackets around blocks: a block is simply indented by 4 spaces.

## Values and variables

```mcode
let pi = 3.14159       # let: never changes
var score = 10         # var: can change
score += 5
count = 3              # a plain name works like var
let big = 1_000_000
let ready = true
say score, count, big, ready
say 7 / 2, 7 // 2, 7 % 2, 2 ** 10
```

| Type | Examples |
|---|---|
| `int` | `5`, `-3`, `1_000`, `0xff` |
| `float` | `3.14`, `1e6` |
| `text` | `"hello {name}"`, `'no {braces} here'` |
| `bool` | `true`, `false` |
| `[int]` | a list: `[1, 2, 3]` |
| `{text: int}` | a map: `{"a": 1}` |
| `{int}` | a set: `{1, 2, 3}` |
| `(int, text)` | a pair or longer: `(1, "a")` |
| `text?` | a text or `none` |

Types are found automatically. You write them only where you want to: `let ages: {text: int} = {}`.

Convert with `int("42")`, `float("1.5")`, `text(99)`. When the text may be wrong, `"abc".to_int()` gives `none` instead of an error.

## Text

```mcode
let s = "Mcode is fun"
say s.length(), s.upper(), s.replace("fun", "fast")
say s.words(), s.split(" ").reverse().join(" ")
say s.starts_with("Mc"), "fun" in s, s[0], s.slice(0, 5)
let price = 1234.5
say "{price:.2} | {price:,.1} | {7:03} | {s:>16}|"
let long = """
    Text over
    several lines
    """
say long
```

After `:` comes the format: `.2` decimal places, `,` separators, `03` zeros in front, `>8` and `<8` width.

## Choosing

```mcode
let age = 20
if age < 13
    say "child"
else if age < 18
    say "teenager"
else
    say "adult"

let ticket = if age < 18 then 5 else 10
say ticket

let day = 6
match day
    6, 7 -> say "weekend"
    1..5 -> say "work"
    else -> say "?"
```

Combine conditions with `and`, `or`, `not`. Compare with `==`, `!=`, `<`, `<=`, `>`, `>=`.

## Repeating

```mcode
for i in 1..3
    say i
for i in 0..<10 by 5
    say "step {i}"
for name in ["Ali", "Sara"]
    say "hi {name}"
for i, name in ["a", "b"]
    say i, name
var n = 3
while n > 0
    n -= 1
repeat 2
    say "again"
```

`1..3` includes the 3, `0..<3` stops before it. `break` leaves a loop, `continue` goes to the next round.

## Lists, maps and sets

```mcode
let nums = [5, 2, 9]
nums.add(4)
say nums.sort(), nums.sum(), nums.max(), nums[0], nums[-1]
say nums.map(n -> n * 10), nums.filter(n -> n > 4)
let squares = [n * n for n in 1..5 if n != 3]
say squares

let ages = {"Ali": 30, "Sara": 25}
ages["Reza"] = 41
for name, age in ages
    say name, age
say ages.get("Nobody") or 0, "Ali" in ages, ages.keys()

let seen = {1, 2}
seen.add(2)
say seen.length()
```

`n -> n * 10` is a small function. Functions that take a function can also get a block: `button.on_click() do`.

## Functions

```mcode
func area(width: float, height: float = 1.0) -> float
    return width * height

func double(x) = x * 2

say area(3, 4), area(5), area(height: 2, width: 8)
say double(4), double("ab")

func apply(n: int, change: (int) -> int) -> int = change(n)
say apply(5, x -> x + 1)
```

A parameter can have a default value, and you can use its name when you call the function. Parameters without a type accept every type that fits.

## Your own types

```mcode
type Account
    owner: text
    balance = 0
    func deposit(amount: int)
        my.balance += amount
    func to_text() -> text = "{my.owner}: {my.balance}"

let a = Account("Sara")
a.deposit(50)
say a, a.balance

type Point(x: int, y: int)
    func plus(o: Point) -> Point = Point(my.x + o.x, my.y + o.y)
say Point(1, 2) + Point(3, 4)
```

`my.field` is a field of the value itself, `me` is the whole value. Functions named `plus`, `minus`, `times`, `compare`, `equals` give your type the operators `+ - * < ==`. Names that start with `_` stay private in their file.

## One of several: choice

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

The compiler checks that `match` handles every case.

## Maybe nothing: none

```mcode
func find_age(name: text) -> int?
    return if name == "Ali" then 30 else none

let age = find_age("Zahra")
if age != none
    say "next year: {age + 1}"
else
    say "unknown"
say find_age("Zahra") or 18
say find_age("Ali")! + 1
```

Only a type with `?` can be `none`, and the compiler makes you check it. `or` gives a replacement, `!` says "I am sure".

## Problems

```mcode
func divide(a: int, b: int) -> int
    if b == 0
        fail error("cannot divide by zero", kind: "math")
    return a // b

try
    say divide(6, 0)
catch e
    say "problem: {e.message}"
finally
    say "done"
```

## Tests

```mcode
func is_even(n: int) = n % 2 == 0

test "even numbers"
    assert is_even(4)
    assert not is_even(7)
```

Press F6 to run the tests of a file. Code below the last test does not run then, so put `app.run()` at the end.

## Interfaces and extensions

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

## Several files

Put helpers in `helpers.mcode` next to your program and write `use helpers`. Then call `helpers.name()`. A library works the same way: `use math`, then `math.sqrt(2)`.

## Files, JSON and the internet

```mcode
use files
use json
use time

files.write("note.txt", "remember the milk")
say files.read("note.txt")

type Song
    title: text
    year: int
let song: Song = json.parse('{"title": "Morning", "year": 1999}')
say song.title, json.write(song)
say time.now().format("yyyy-MM-dd HH:mm")
```

Reading a web page is one line: `http.get("https://example.com").text()` (with `use http`).

Values after the program's name are in `args()`, and the library `cli` turns them into options with automatic help.

## Doing things at the same time

```mcode
use parallel
use time

func slow(n: int) -> int
    time.sleep(0.2)
    return n * n

say parallel.map([1, 2, 3, 4], slow)
let task = parallel.start(() -> slow(9))
say "working..."
say task.wait()
```

Use a lock when several tasks change the same variable: `lock.use(() -> total += 1)`.

## A window

```mcode
use gui

let w = gui.window("Hello", 360, 220)
w.title("What is your name?")
let name = w.input()
let answer = w.label()
w.button("Say hello") do
    answer.set_text("Hello, {name.text()}!")
w.run()
```

There are also `checkbox`, `choice`, `list`, `table`, `text_area`, `slider`, `progress`, `canvas`, menus and dialogs. `w.row()` puts parts beside each other. For Persian use `gui.window("...", rtl: true)`.

## A web application

```mcode
use web

let app = web.app()
app.get("/", _ -> "Hello from Mcode")
app.get("/hello/:name") do req
    return web.json({"hello": req.param("name")})
app.run(8080)
```

Start it and click the address in the output. The library `live` makes pages that react to clicks without JavaScript, and `database` stores data in a file. The example "fullstack todo" shows all of it together.

## Make an .exe

Press **Build .exe** (F7). You get one small file that runs on every 64-bit Windows computer without Mcode. Put an `icon.ico` in the same folder to give it an icon. In a terminal: `mcode build main.mcode -o MyApp.exe`.

## Using Windows functions directly

```mcode
extern func GetTickCount64() -> int in "kernel32"
extern func MessageBeep(kind: uint32) -> int32 in "user32"
say "Windows runs for {GetTickCount64() // 60000} minutes"
```

## Coming from another language

| You know | In Mcode |
|---|---|
| `print(x)` | `say x` |
| `input("? ")` | `ask("? ")` |
| `def f(x):` / `function f(x) {` | `func f(x)` |
| `class` / `struct` | `type` |
| `enum` | `choice` |
| `self.x` / `this.x` | `my.x` |
| `elif` | `else if` |
| `a if c else b` / `c ? a : b` | `if c then a else b` |
| `&&`, `\|\|`, `!` | `and`, `or`, `not` |
| `null`, `None` | `none` |
| `raise` / `throw` | `fail error("...")` |
| `len(x)` | `x.length()` |
| `x.append(1)` / `x.push(1)` | `x.add(1)` |
