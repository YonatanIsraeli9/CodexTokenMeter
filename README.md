# TokenMeter — Codex Token Usage Monitor

[עברית](#עברית) | [English](#english)

## עברית

**TokenMeter** היא תוכנה חינמית ולא רשמית ל-Windows המציגה נתוני שימוש מתוך היומנים המקומיים של Codex.

### יכולות
- הצגת צריכת טוקנים לפי משימות, פרויקטים, מודלים ורמות חשיבה.
- הפרדה בין קלט חדש, קלט מהמטמון ופלט; טוקנים של חשיבה הם חלק מהפלט ואינם נספרים פעמיים.
- אחוזי מכסה ומועדי איפוס **רק כאשר Codex רשם את הנתונים ביומנים**.
- ממשק בעברית ובאנגלית, מצב כהה ובהיר, רענון וייצוא CSV.
- כפתור להסתרת תוכן ההודעות בעת צילום מסך או שיתוף מסך.
- ללא חשבון נוסף, מפתח API, חבילות צד שלישי או שירות ענן.

### הפעלה
1. הורידו קובץ EXE מהגרסה הרשמית ב-GitHub Releases, לאחר שתפורסם.
2. הפעילו ב-Windows. התוכנה פותחת דפדפן בכתובת `127.0.0.1` אקראית.
3. הנתונים נקראים מתוך `%USERPROFILE%\.codex\sessions`, או מתוך `CODEX_HOME\sessions` אם הוגדר `CODEX_HOME`.
4. כדי לסגור לחלוטין, סגרו את תהליך TokenMeter.

**חשוב:** ייתכן ש-Windows SmartScreen יציג אזהרה משום שהקובץ אינו חתום דיגיטלית. אין לבטל הגנות Windows באופן גורף.

### פרסום גרסה ל-GitHub Releases
לאחר בדיקת התוכנה על Windows:
1. פתחו את לשונית **Actions** במאגר.
2. בחרו **Test and build Windows** ולחצו **Run workflow**.
3. הזינו מספר גרסה (למשל `v1.5.0`) וסמנו `publish_preview`.
4. אחרי הצלחת הבדיקות והבנייה, תפורסם **גרסת ניסיון (Pre-release)** עם קובץ EXE וקובץ SHA256.

אין להציג קובץ שלא נבדק כהפצה יציבה. קובץ ההפעלה אינו חתום דיגיטלית.

### דיוק ומגבלות
- נתוני שימוש הם הערכים שנרשמו ביומנים ולא מדידה רשמית של חיוב או מכסת המנוי.
- מספר הטוקנים ללא מטמון אינו שקול לכמות המכסה שנוצלה.
- הנתונים על המכסה הם *תמונת מצב אחרונה*, לא קריאה חיה מחשבון OpenAI. אם הם ישנים, יש להתייחס אליהם בהתאם.
- שיוך הטוקנים להודעות ולפרויקטים מבוסס על סדר האירועים ביומן ועלול להיות חלקי.
- בדיקת התוכנה במחשב Windows נוסף טרם אומתה באופן עצמאי. לפני הפצה רחבה יש לבדוק את קובץ ההפעלה מול התקנת Codex אמיתית.

### פרטיות ואבטחה
- שרת HTTP פועל על `127.0.0.1` בלבד, בנתיב גישה אקראי לכל הפעלה.
- אין שליחה יזומה של תוכן היומנים לשרת חיצוני.
- ההודעות עשויות להכיל נתיבים, פקודות, שמות ומידע אישי: הפעילו **הסתר תוכן** לפני שיתוף מסך. מסנן הנתיבים אינו מבטיח אנונימיזציה מלאה.
- ייצוא CSV אינו כולל תוכן הודעות.
- קוד המקור אינו כולל יומנים אישיים, סיסמאות או מפתחות API.

### פיתוח ובנייה
דרוש Go 1.23 ומעלה:
```sh
go test ./...
go vet ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o TokenMeter.exe .
```
ב-Windows ניתן להריץ `go build -o TokenMeter.exe .` אך חלון קונסולה יופיע.

### דיווח תקלות
פתחו Issue ב-GitHub. **אל תצרפו יומני Codex מלאים**: הם עלולים להכיל מידע פרטי. צרפו רק נתונים דמיוניים או מקטעים שעברו הסרה יסודית של פרטים אישיים.

## English

**TokenMeter** is a free, unofficial, local Windows dashboard for Codex session logs. It shows recorded token usage by task, project, model, and reasoning effort. It also displays logged quota snapshots and reset timestamps when available. It is not a live quota API and cannot calculate your subscription balance from token counts.

Download Windows builds from Releases when published, or build from source with Go 1.23+. The app reads `~/.codex/sessions` (or `CODEX_HOME/sessions`), runs a loopback-only local server, and opens your web browser. No API key is required. Prompt contents can be sensitive; use the **Hide prompts** control before screen sharing. Please do not post raw Codex logs in issues.

**Not affiliated with or endorsed by OpenAI.**

## License
MIT — see [LICENSE](LICENSE).
