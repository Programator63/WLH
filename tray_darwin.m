// Окно, главное меню и значок в строке меню. Закрытие окна прячет его: сайты продолжают работать,
// а программа остаётся значком в строке меню, откуда ею можно управлять.
#import <Cocoa/Cocoa.h>
#import <UserNotifications/UserNotifications.h>
#import <objc/runtime.h>

extern char *goTrayItems(void); // строки «id \t состояние \t название»; память освобождает вызывающий
extern void goTrayToggle(char *id);
extern void goTrayAll(int start);
extern void goTrayQuit(void);
extern char *goTr(char *s);

// T переводит строку меню на язык, выбранный в настройках.
static NSString *T(NSString *s) {
	char *raw = goTr((char *)s.UTF8String);
	NSString *out = [NSString stringWithUTF8String:raw];
	free(raw);
	return out;
}

@interface WLHTray : NSObject <NSWindowDelegate, NSMenuDelegate, UNUserNotificationCenterDelegate>
@property(strong) NSWindow *window;
@property(strong) NSStatusItem *item;
@end

static WLHTray *tray;

@implementation WLHTray
- (void)show:(id)sender {
	[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
	[self.window makeKeyAndOrderFront:nil];
	[NSApp activateIgnoringOtherApps:YES];
}
- (BOOL)windowShouldClose:(NSWindow *)w {
	[w orderOut:nil];
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory]; // без окна значок в Dock не нужен
	return NO;
}
- (void)quit:(id)sender { goTrayQuit(); }
- (void)toggle:(NSMenuItem *)i { goTrayToggle((char *)[i.representedObject UTF8String]); }
- (void)startAll:(id)sender { goTrayAll(1); }
- (void)stopAll:(id)sender { goTrayAll(0); }
- (NSMenuItem *)add:(NSString *)title to:(NSMenu *)m action:(SEL)a {
	NSMenuItem *i = [m addItemWithTitle:title action:a keyEquivalent:@""];
	i.target = self;
	return i;
}
// меню собирается заново при каждом открытии, чтобы состояния были свежими
- (void)menuNeedsUpdate:(NSMenu *)m {
	[m removeAllItems];
	[self add:T(@"Открыть WLH") to:m action:@selector(show:)];
	[m addItem:[NSMenuItem separatorItem]];
	char *raw = goTrayItems();
	NSString *text = [NSString stringWithUTF8String:raw];
	free(raw);
	int total = 0, up = 0;
	NSMutableArray<NSMenuItem *> *rows = [NSMutableArray array];
	for (NSString *line in [text componentsSeparatedByString:@"\n"]) {
		NSArray<NSString *> *f = [line componentsSeparatedByString:@"\t"];
		if (f.count < 3) continue;
		BOOL running = [f[1] isEqualToString:@"running"] || [f[1] isEqualToString:@"starting"];
		total++;
		up += running;
		NSString *mark = [f[1] isEqualToString:@"crashed"] ? T(@" — упал") : @"";
		NSMenuItem *i = [[NSMenuItem alloc] initWithTitle:[f[2] stringByAppendingString:mark] action:@selector(toggle:) keyEquivalent:@""];
		i.target = self;
		i.representedObject = f[0];
		i.state = running ? NSControlStateValueOn : NSControlStateValueOff; // галочка — работает; нажатие запускает или останавливает
		[rows addObject:i];
	}
	if (!total) {
		[m addItemWithTitle:T(@"Сайтов и баз пока нет") action:nil keyEquivalent:@""];
	} else {
		[m addItemWithTitle:[NSString stringWithFormat:T(@"Работает %d из %d"), up, total] action:nil keyEquivalent:@""];
		for (NSMenuItem *i in rows) [m addItem:i];
		[m addItem:[NSMenuItem separatorItem]];
		if (up < total) [self add:T(@"Запустить всё") to:m action:@selector(startAll:)];
		if (up) [self add:T(@"Остановить всё") to:m action:@selector(stopAll:)];
	}
	[m addItem:[NSMenuItem separatorItem]];
	[self add:T(@"Завершить WLH") to:m action:@selector(quit:)];
}
// macOS спрашивает это, только когда программа впереди. Окно на экране — уведомление уже видно в нём, баннер не нужен;
// окно закрыто в значок — показываем баннер, иначе событие никто не увидит.
- (void)userNotificationCenter:(UNUserNotificationCenter *)c willPresentNotification:(UNNotification *)n withCompletionHandler:(void (^)(UNNotificationPresentationOptions))done {
	done(NSApp.keyWindow.isVisible ? 0 : UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionList | UNNotificationPresentationOptionSound);
}
@end

// Повторный запуск программы или щелчок по значку в Dock возвращает спрятанное окно.
static BOOL reopen(id self, SEL cmd, NSApplication *app, BOOL visible) {
	[tray show:nil];
	return NO;
}

// Без главного меню в окне не работают Cmd+C, Cmd+V, Cmd+A и Cmd+Q.
static void appMenu(void) {
	NSMenu *bar = [NSMenu new];
	NSMenuItem *appItem = [bar addItemWithTitle:@"" action:nil keyEquivalent:@""];
	NSMenu *app = [[NSMenu alloc] initWithTitle:@"WLH"];
	[app addItemWithTitle:T(@"Скрыть WLH") action:@selector(hide:) keyEquivalent:@"h"];
	[app addItem:[NSMenuItem separatorItem]];
	[app addItemWithTitle:T(@"Завершить WLH") action:@selector(quit:) keyEquivalent:@"q"].target = tray;
	appItem.submenu = app;
	NSMenuItem *editItem = [bar addItemWithTitle:@"" action:nil keyEquivalent:@""];
	NSMenu *edit = [[NSMenu alloc] initWithTitle:T(@"Правка")];
	[edit addItemWithTitle:T(@"Отменить") action:@selector(undo:) keyEquivalent:@"z"];
	[edit addItemWithTitle:T(@"Повторить") action:@selector(redo:) keyEquivalent:@"Z"];
	[edit addItem:[NSMenuItem separatorItem]];
	[edit addItemWithTitle:T(@"Вырезать") action:@selector(cut:) keyEquivalent:@"x"];
	[edit addItemWithTitle:T(@"Скопировать") action:@selector(copy:) keyEquivalent:@"c"];
	[edit addItemWithTitle:T(@"Вставить") action:@selector(paste:) keyEquivalent:@"v"];
	[edit addItemWithTitle:T(@"Выбрать всё") action:@selector(selectAll:) keyEquivalent:@"a"];
	[edit addItem:[NSMenuItem separatorItem]];
	[edit addItemWithTitle:T(@"Закрыть окно") action:@selector(performClose:) keyEquivalent:@"w"];
	editItem.submenu = edit;
	NSApp.mainMenu = bar;
}

void wlhRelabel(void) {
	if (tray) dispatch_async(dispatch_get_main_queue(), ^{ appMenu(); });
}

void wlhSetup(void *w) {
	NSWindow *win = (__bridge NSWindow *)w;
	// заголовок окна сливается с чёрным фоном приложения; за него по-прежнему можно тянуть окно
	win.titlebarAppearsTransparent = YES;
	win.titleVisibility = NSWindowTitleHidden;
	win.backgroundColor = NSColor.blackColor;
	win.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];

	tray = [WLHTray new];
	tray.window = win;
	win.delegate = tray;
	tray.item = [NSStatusBar.systemStatusBar statusItemWithLength:NSVariableStatusItemLength];
	NSImage *icon = [NSImage imageWithSystemSymbolName:@"cpu" accessibilityDescription:@"WLH"];
	if (icon) { icon.template = YES; tray.item.button.image = icon; } else { tray.item.button.title = @"WLH"; }
	tray.item.button.toolTip = @"WLH";
	NSMenu *menu = [NSMenu new];
	menu.delegate = tray;
	tray.item.menu = menu;
	appMenu();

	id delegate = NSApp.delegate;
	if (delegate && class_addMethod([delegate class], @selector(applicationShouldHandleReopen:hasVisibleWindows:), (IMP)reopen, "c@:@c")) {
		NSApp.delegate = nil; // NSApplication запоминает, что умеет делегат, в момент назначения
		NSApp.delegate = delegate;
	}

	if (getenv("WLH_SELFTEST")) { // проверка без мыши: собрать меню, спрятать окно и вернуть его
		dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
			[tray menuNeedsUpdate:menu];
			NSMutableArray *titles = [NSMutableArray array];
			for (NSMenuItem *i in menu.itemArray) [titles addObject:i.isSeparatorItem ? @"—" : [NSString stringWithFormat:@"%@%@", i.state ? @"✓" : @"", i.title]];
			fprintf(stderr, "SELFTEST menu: %s\n", [[titles componentsJoinedByString:@" | "] UTF8String]);
			[win performClose:nil];
			fprintf(stderr, "SELFTEST after close: visible=%d\n", win.isVisible);
			[NSApp.delegate applicationShouldHandleReopen:NSApp hasVisibleWindows:NO];
			fprintf(stderr, "SELFTEST after reopen: visible=%d\n", win.isVisible);
			for (NSMenuItem *i in menu.itemArray) if (i.action == @selector(toggle:)) { [tray toggle:i]; fprintf(stderr, "SELFTEST toggled: %s\n", i.title.UTF8String); break; }
		});
	}
}

// Уведомление в Центр уведомлений. Центр доступен только программе из пакета .app: без идентификатора пакета он падает.
// Разрешение macOS спрашивает у пользователя один раз, при первом уведомлении.
void wlhNotify(char *title, char *body) {
	if (!NSBundle.mainBundle.bundleIdentifier) return;
	NSString *t = [NSString stringWithUTF8String:title], *b = [NSString stringWithUTF8String:body];
	UNUserNotificationCenter *center = UNUserNotificationCenter.currentNotificationCenter;
	if (tray) center.delegate = tray;
	[center requestAuthorizationWithOptions:UNAuthorizationOptionAlert | UNAuthorizationOptionSound completionHandler:^(BOOL granted, NSError *error) {
		if (!granted) { NSLog(@"WLH: уведомления macOS не разрешены: %@", error); return; }
		UNMutableNotificationContent *c = [UNMutableNotificationContent new];
		c.title = t;
		c.body = b;
		[center addNotificationRequest:[UNNotificationRequest requestWithIdentifier:NSUUID.UUID.UUIDString content:c trigger:nil] withCompletionHandler:nil];
	}];
}
