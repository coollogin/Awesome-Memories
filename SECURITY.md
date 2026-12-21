# Безопасность и приватность

- Deny by default; server-side authorization; least privilege.
- Проверять ACL на album/media lists, search, thumbnails, previews, originals, downloads, video, metadata, shares и DS Photo API.
- UUID/непредсказуемый URL не заменяет авторизацию.
- Контейнер без privileged; не монтировать Docker socket или host root; originals read-only по умолчанию.
- Секреты вне Git и image layers; pinned dependencies/images; проверка уязвимостей.
- Безопасные password hashes, secure session cookies, TLS для удалённого доступа, rate limiting, отзыв сессий.
- Public shares: случайные токены, scope, expiry, revoke, optional password.
- Metadata — недоверенный ввод: экранировать в UI, защищаться от path traversal/symlink escape; проверять принадлежность Sidecar.
- Write-back только явно, с backup и permission check.
- Не передавать фото, EXIF/GPS, лица и личные данные внешним сервисам без явного согласия.
- Логи не содержат пароли, токены, cookie, секретные URL и содержимое фото.


## Подготовка к открытию исходного кода
До перевода GitHub-репозитория из Private в Public проводится отдельный аудит текущих файлов и всей Git-истории: секреты и их следы, персональные данные, внутренние адреса/пути, фото и метаданные, тестовые fixtures, лицензии и notices, CI artifacts и Docker images. Простого удаления файла из последнего commit недостаточно: секреты из истории считаются раскрытыми и должны быть отозваны/ротированы. Публичная публикация выполняется только владельцем после проверки и явного подтверждения.
