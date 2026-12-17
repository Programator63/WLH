package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

// Заголовок окна сливается с чёрным фоном приложения; за него по-прежнему можно тянуть окно.
static void darkTitlebar(void *w) {
	NSWindow *win = (NSWindow *)w;
	win.titlebarAppearsTransparent = YES;
	win.titleVisibility = NSWindowTitleHidden;
	win.backgroundColor = NSColor.blackColor;
	win.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
}

// Без главного меню в окне не работают Cmd+C, Cmd+V, Cmd+A и Cmd+Q.
static void appMenu(void) {
	NSMenu *bar = [NSMenu new];
	NSMenuItem *appItem = [bar addItemWithTitle:@"" action:nil keyEquivalent:@""];
	NSMenu *app = [[NSMenu alloc] initWithTitle:@"WLH"];
	[app addItemWithTitle:@"Скрыть WLH" action:@selector(hide:) keyEquivalent:@"h"];
	[app addItem:[NSMenuItem separatorItem]];
	[app addItemWithTitle:@"Завершить WLH" action:@selector(performClose:) keyEquivalent:@"q"]; // закрытие окна останавливает сайты и завершает программу
	appItem.submenu = app;
	NSMenuItem *editItem = [bar addItemWithTitle:@"" action:nil keyEquivalent:@""];
	NSMenu *edit = [[NSMenu alloc] initWithTitle:@"Правка"];
	[edit addItemWithTitle:@"Отменить" action:@selector(undo:) keyEquivalent:@"z"];
	[edit addItemWithTitle:@"Повторить" action:@selector(redo:) keyEquivalent:@"Z"];
	[edit addItem:[NSMenuItem separatorItem]];
	[edit addItemWithTitle:@"Вырезать" action:@selector(cut:) keyEquivalent:@"x"];
	[edit addItemWithTitle:@"Скопировать" action:@selector(copy:) keyEquivalent:@"c"];
	[edit addItemWithTitle:@"Вставить" action:@selector(paste:) keyEquivalent:@"v"];
	[edit addItemWithTitle:@"Выбрать всё" action:@selector(selectAll:) keyEquivalent:@"a"];
	editItem.submenu = edit;
	NSApp.mainMenu = bar;
}
*/
import "C"

import "unsafe"

func darkTitlebar(w unsafe.Pointer) { C.darkTitlebar(w); C.appMenu() }
