// English and Persian texts of the editor
const T = {
  tagline: ['Readable code, small and fast programs', 'کد خوانا، برنامه‌های کوچک و سریع'],
  files: ['Files', 'فایل‌ها'], search: ['Search', 'جستجو'], libs: ['Libraries', 'کتابخانه‌ها'], learn: ['Learn', 'آموزش'], examples: ['Examples', 'نمونه‌ها'],
  settings: ['Settings', 'تنظیمات'], run: ['Run', 'اجرا'], stop: ['Stop', 'توقف'], test: ['Run tests', 'اجرای تست‌ها'], build: ['Build .exe', 'ساخت فایل exe'], runWindow: ['Run in a console window', 'اجرا در پنجره‌ی کنسول'],
  newProject: ['New project', 'پروژه‌ی جدید'], openFolder: ['Open folder', 'باز کردن پوشه'], newFile: ['New file', 'فایل جدید'], newFolder: ['New folder', 'پوشه‌ی جدید'],
  save: ['Save', 'ذخیره'], saveAll: ['Save all', 'ذخیره‌ی همه'], close: ['Close', 'بستن'], cancel: ['Cancel', 'انصراف'], create: ['Create', 'ساختن'], open: ['Open', 'باز کردن'], rename: ['Rename', 'تغییر نام'], remove: ['Delete', 'حذف'],
  openOutside: ['Open with Windows', 'باز کردن با ویندوز'], name: ['Name', 'نام'], where: ['Folder', 'پوشه'], choose: ['Choose', 'انتخاب'], chooseThis: ['Use this folder', 'همین پوشه'],
  output: ['Output', 'خروجی'], problems: ['Problems', 'مشکلات'], clear: ['Clear', 'پاک کردن'], noProblems: ['No problems found.', 'مشکلی پیدا نشد.'], hidePanel: ['Hide panel', 'بستن پنل'],
  inputHint: ['Type an answer for the program and press Enter', 'پاسخ برنامه را بنویس و Enter بزن'],
  running: ['Running', 'در حال اجرا'], compiling: ['Compiling…', 'در حال کامپایل…'], building: ['Building…', 'در حال ساخت…'], finished: ['Finished in {0}', 'در {0} تمام شد'], failed: ['Ended with code {0} after {1}', 'با کد {0} بعد از {1} تمام شد'], stopped: ['Stopped', 'متوقف شد'],
  built: ['Built {0} ({1})', '{0} ساخته شد ({1})'], showFile: ['Show in folder', 'نمایش در پوشه'], outputEmpty: ['Press F5 to run the open file. What it says appears here.', 'برای اجرای فایل باز، F5 را بزن. خروجی برنامه اینجا دیده می‌شود.'],
  recent: ['Recent', 'اخیر'], start: ['Start', 'شروع'], noFolder: ['No folder is open yet.', 'هنوز پوشه‌ای باز نیست.'],
  searchHint: ['Search in all files', 'جستجو در همه‌ی فایل‌ها'], noHits: ['Nothing found.', 'چیزی پیدا نشد.'], libHint: ['Filter libraries', 'فیلتر کتابخانه‌ها'], fnHint: ['Filter functions', 'فیلتر تابع‌ها'],
  addUse: ['Add “use {0}” to my file', 'افزودن «use {0}» به فایل من'], tryIt: ['Try it', 'امتحان کن'], copy: ['Copy', 'کپی'],
  theme: ['Theme', 'پوسته'], dark: ['Dark', 'تیره'], light: ['Light', 'روشن'], language: ['Language', 'زبان'], fontSize: ['Text size', 'اندازه‌ی متن'], autosave: ['Save automatically', 'ذخیره‌ی خودکار'],
  unsaved: ['Save the changes in {0}?', 'تغییرات {0} ذخیره شود؟'], dontSave: ["Don't save", 'ذخیره نکن'], askDelete: ['Move {0} to the recycle bin?', '{0} به سطل بازیافت برود؟'],
  nothingToRun: ['Open an .mcode file first.', 'اول یک فایل mcode باز کن.'], line: ['Line', 'خط'], column: ['column', 'ستون'], errors: ['Errors: {0}', '{0} خطا'], warnings: ['Hints: {0}', '{0} نکته'], ok: ['No mistakes', 'بدون خطا'],
  commands: ['Type a command', 'یک دستور بنویس'], quickOpen: ['Type a file name', 'نام فایل را بنویس'], palette: ['All commands', 'همه‌ی دستورها'], goto: ['Go to file', 'رفتن به فایل'], find: ['Find in file', 'جستجو در فایل'], comment: ['Comment line', 'کامنت کردن خط'], definition: ['Go to definition', 'رفتن به تعریف'], welcome: ['Welcome page', 'صفحه‌ی شروع'],
  kind_console: ['Console program', 'برنامه‌ی کنسول'], kind_web: ['Web application', 'برنامه‌ی وب (فول‌استک)'], kind_api: ['Web service (API)', 'سرویس وب (API)'], kind_gui: ['Windows program', 'برنامه‌ی پنجره‌ای'], kind_game: ['Game', 'بازی'], kind_desktop: ['Desktop app with HTML', 'برنامه‌ی دسکتاپ با HTML'],
  kdoc_console: ['Text in, text out. The best start.', 'ورودی و خروجی متنی؛ بهترین شروع.'], kdoc_web: ['Database, server and an interactive page in one file.', 'دیتابیس، سرور و صفحه‌ی تعاملی در یک فایل.'], kdoc_api: ['JSON for other programs, with tests.', 'داده‌ی JSON برای برنامه‌های دیگر، همراه تست.'], kdoc_gui: ['Real windows, buttons, lists and menus.', 'پنجره، دکمه، لیست و منوی واقعی.'], kdoc_game: ['Pictures, keys and sound, 60 times a second.', 'تصویر، کلید و صدا، ۶۰ بار در ثانیه.'], kdoc_desktop: ['An own window drawn with HTML and CSS.', 'یک پنجره‌ی مستقل با HTML و CSS.'],
  gone: ['Mcode Studio was closed. Start it again from the Start menu; your open changes are kept.', 'Mcode Studio بسته شده است. دوباره از منوی استارت بازش کن؛ تغییراتت نگه داشته شده‌اند.'],
  restored: ['Unsaved changes were restored.', 'تغییرات ذخیره‌نشده برگردانده شد.'], fileMenu: ['File', 'فایل'], readOnly: ['Libraries can be read here but not changed.', 'کتابخانه‌ها فقط خواندنی‌اند.'],
};
let k = 0;
export const setLang = l => { k = l === 'fa' ? 1 : 0; document.documentElement.lang = l; document.documentElement.dir = l === 'fa' ? 'rtl' : 'ltr'; };
export const t = (id, ...a) => (T[id] ? T[id][k] : id).replace(/\{(\d)\}/g, (_, i) => a[i]);
export const isFa = () => k === 1;
export const num = n => k ? String(n).replace(/\d/g, d => '۰۱۲۳۴۵۶۷۸۹'[d]) : String(n);
