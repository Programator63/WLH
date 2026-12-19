// Домены не на .localhost: строка в /etc/hosts.
package web

import (
	"errors"

	"github.com/Programator63/WLH/internal/core"
)

// AddHost дописывает домен в /etc/hosts; macOS показывает системный запрос пароля администратора.
func AddHost(domain string) error {
	if !core.DomainRe.MatchString(domain) { // в root-шелл попадают только [a-z0-9.-]
		return errors.New(core.Tr("У сайта нет домена"))
	}
	_, err := core.Run("osascript", "-e", `do shell script "echo '127.0.0.1 `+domain+`' >> /etc/hosts" with administrator privileges`)
	return err
}

// AutoHost — то же без вопроса в программе, если пользователь просил запомнить выбор. Только по действию пользователя
// (сохранил или запустил сайт), не по таймеру: отказ в окне пароля не должен вызывать его снова и снова.
func AutoHost(domain string) {
	if domain != "" && core.AutoHosts() && !ResolvesLocally(domain) {
		go AddHost(domain)
	}
}
