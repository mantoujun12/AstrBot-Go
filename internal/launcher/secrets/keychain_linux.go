//go:build linux

package secrets

import (
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"
)

// The Linux backend uses the freedesktop.org Secret Service over D-Bus. The
// attribute and label conventions match the `keyring` crate (v3.6.3) used by
// the previous Rust backend, including the legacy default-collection lookup
// for items created without a target attribute. Existing secrets written by
// Tauri builds therefore stay readable.
func init() {
	RegisterBackend(linuxSecretServiceBackend{})
}

const (
	secretServiceBusName      = "org.freedesktop.secrets"
	secretServicePath         = dbus.ObjectPath("/org/freedesktop/secrets")
	secretServiceInterface    = "org.freedesktop.Secret.Service"
	secretCollectionInterface = "org.freedesktop.Secret.Collection"
	secretItemInterface       = "org.freedesktop.Secret.Item"
	secretPromptInterface     = "org.freedesktop.Secret.Prompt"
	secretSessionInterface    = "org.freedesktop.Secret.Session"

	keyringCrateVersion = "3.6.3"
)

type secretServiceSecret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

type secretServiceClient struct {
	conn    *dbus.Conn
	session dbus.ObjectPath
}

type linuxSecretServiceBackend struct{}

func secretServiceAttributes(key string) map[string]string {
	return map[string]string{
		"service":     ServiceName,
		"username":    key,
		"target":      "default",
		"application": "rust-keyring",
	}
}

func secretServiceSearchAttributes(key string, includeTarget bool) map[string]string {
	attributes := map[string]string{
		"service":  ServiceName,
		"username": key,
	}
	if includeTarget {
		attributes["target"] = "default"
	}
	return attributes
}

func secretServiceLabel(key string) string {
	return fmt.Sprintf("%s@%s:default (keyring v%s)", key, ServiceName, keyringCrateVersion)
}

func openSecretService() (*secretServiceClient, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	client := &secretServiceClient{conn: conn}
	var output dbus.Variant
	err = client.object(secretServicePath).
		Call(secretServiceInterface+".OpenSession", 0, "plain", dbus.MakeVariant("")).
		Store(&output, &client.session)
	if err == nil && (client.session == "" || client.session == "/") {
		err = errors.New("secret service did not open a session")
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return client, nil
}

func (c *secretServiceClient) object(path dbus.ObjectPath) dbus.BusObject {
	return c.conn.Object(secretServiceBusName, path)
}

func (c *secretServiceClient) close() {
	_ = c.object(c.session).Call(secretSessionInterface+".Close", 0)
	_ = c.conn.Close()
}

func (c *secretServiceClient) prompt(path dbus.ObjectPath) (dbus.Variant, error) {
	if path == "" || path == "/" {
		return dbus.MakeVariant(""), nil
	}
	match := []dbus.MatchOption{
		dbus.WithMatchSender(secretServiceBusName),
		dbus.WithMatchObjectPath(path),
		dbus.WithMatchInterface(secretPromptInterface),
		dbus.WithMatchMember("Completed"),
	}
	if err := c.conn.AddMatchSignal(match...); err != nil {
		return dbus.Variant{}, err
	}
	defer c.conn.RemoveMatchSignal(match...)
	signals := make(chan *dbus.Signal, 1)
	c.conn.Signal(signals)
	defer c.conn.RemoveSignal(signals)
	if err := c.object(path).Call(secretPromptInterface+".Prompt", 0, "").Err; err != nil {
		return dbus.Variant{}, err
	}
	for {
		select {
		case signal, ok := <-signals:
			if !ok {
				return dbus.Variant{}, errors.New("secret service connection closed")
			}
			if signal.Path != path || signal.Name != secretPromptInterface+".Completed" {
				continue
			}
			var dismissed bool
			var result dbus.Variant
			if err := dbus.Store(signal.Body, &dismissed, &result); err != nil {
				return dbus.Variant{}, err
			}
			if dismissed {
				return dbus.Variant{}, errors.New("secret service prompt was dismissed")
			}
			return result, nil
		case <-c.conn.Context().Done():
			return dbus.Variant{}, c.conn.Context().Err()
		}
	}
}

func (c *secretServiceClient) locked(path dbus.ObjectPath, iface string) (bool, error) {
	property, err := c.object(path).GetProperty(iface + ".Locked")
	if err != nil {
		return false, err
	}
	locked, ok := property.Value().(bool)
	if !ok {
		return false, errors.New("secret service returned an invalid Locked property")
	}
	return locked, nil
}

func (c *secretServiceClient) unlock(path dbus.ObjectPath, iface string) error {
	locked, err := c.locked(path, iface)
	if err != nil || !locked {
		return err
	}
	var unlocked []dbus.ObjectPath
	var prompt dbus.ObjectPath
	if err := c.object(secretServicePath).
		Call(secretServiceInterface+".Unlock", 0, []dbus.ObjectPath{path}).
		Store(&unlocked, &prompt); err != nil {
		return err
	}
	if _, err := c.prompt(prompt); err != nil {
		return err
	}
	locked, err = c.locked(path, iface)
	if err != nil {
		return err
	}
	if locked {
		return errors.New("secret service did not unlock the requested item")
	}
	return nil
}

func (c *secretServiceClient) defaultCollection(create bool) (dbus.ObjectPath, error) {
	var collection dbus.ObjectPath
	if err := c.object(secretServicePath).
		Call(secretServiceInterface+".ReadAlias", 0, "default").
		Store(&collection); err != nil {
		return "", err
	}
	if collection == "" || collection == "/" {
		if !create {
			return "", nil
		}
		var prompt dbus.ObjectPath
		properties := map[string]dbus.Variant{
			secretCollectionInterface + ".Label": dbus.MakeVariant("Login"),
		}
		if err := c.object(secretServicePath).
			Call(secretServiceInterface+".CreateCollection", 0, properties, "default").
			Store(&collection, &prompt); err != nil {
			return "", err
		}
		if prompt != "" && prompt != "/" {
			result, err := c.prompt(prompt)
			if err != nil {
				return "", err
			}
			if err := dbus.Store([]any{result.Value()}, &collection); err != nil {
				return "", err
			}
		}
	}
	if collection == "" || collection == "/" {
		return "", errors.New("secret service has no default collection")
	}
	if err := c.unlock(collection, secretCollectionInterface); err != nil {
		return "", err
	}
	return collection, nil
}

func (c *secretServiceClient) searchService(attributes map[string]string) ([]dbus.ObjectPath, error) {
	var unlocked, locked []dbus.ObjectPath
	if err := c.object(secretServicePath).
		Call(secretServiceInterface+".SearchItems", 0, attributes).
		Store(&unlocked, &locked); err != nil {
		return nil, err
	}
	return append(unlocked, locked...), nil
}

func (c *secretServiceClient) uniqueMatchingItem(key string) (dbus.ObjectPath, bool, error) {
	items, err := c.searchService(secretServiceSearchAttributes(key, true))
	if err != nil {
		return "", false, err
	}
	if len(items) == 0 {
		collection, err := c.defaultCollection(false)
		if err != nil {
			return "", false, err
		}
		if collection == "" {
			return "", false, nil
		}
		if err := c.object(collection).
			Call(secretCollectionInterface+".SearchItems", 0, secretServiceSearchAttributes(key, false)).
			Store(&items); err != nil {
			return "", false, err
		}
	}
	switch len(items) {
	case 0:
		return "", false, nil
	case 1:
		return items[0], true, nil
	default:
		return "", false, errors.New("secret service returned multiple matching items")
	}
}

func (linuxSecretServiceBackend) Set(key, value string) error {
	client, err := openSecretService()
	if err != nil {
		return err
	}
	defer client.close()

	item, found, err := client.uniqueMatchingItem(key)
	if err != nil {
		return err
	}
	if found {
		if err := client.unlock(item, secretItemInterface); err != nil {
			return err
		}
		secret := secretServiceSecret{
			Session:     client.session,
			Parameters:  []byte{},
			Value:       []byte(value),
			ContentType: "text/plain",
		}
		if err := client.object(item).Call(secretItemInterface+".SetSecret", 0, secret).Err; err != nil {
			return err
		}
		return nil
	}

	collection, err := client.defaultCollection(true)
	if err != nil {
		return err
	}
	properties := map[string]dbus.Variant{
		secretItemInterface + ".Attributes": dbus.MakeVariant(secretServiceAttributes(key)),
		secretItemInterface + ".Label":      dbus.MakeVariant(secretServiceLabel(key)),
	}
	secret := secretServiceSecret{
		Session:     client.session,
		Parameters:  []byte{},
		Value:       []byte(value),
		ContentType: "text/plain",
	}
	var itemPath, prompt dbus.ObjectPath
	if err := client.object(collection).
		Call(secretCollectionInterface+".CreateItem", 0, properties, secret, true).
		Store(&itemPath, &prompt); err != nil {
		return err
	}
	if prompt != "" && prompt != "/" {
		result, err := client.prompt(prompt)
		if err != nil {
			return err
		}
		if err := dbus.Store([]any{result.Value()}, &itemPath); err != nil {
			return err
		}
	}
	if itemPath == "" || itemPath == "/" {
		return errors.New("secret service did not store the item")
	}
	return nil
}

func (linuxSecretServiceBackend) Get(key string) (string, bool, error) {
	client, err := openSecretService()
	if err != nil {
		return "", false, err
	}
	defer client.close()

	item, found, err := client.uniqueMatchingItem(key)
	if err != nil {
		return "", false, err
	}
	if !found {
		return "", false, nil
	}
	if err := client.unlock(item, secretItemInterface); err != nil {
		return "", false, err
	}
	var secret secretServiceSecret
	if err := client.object(item).
		Call(secretItemInterface+".GetSecret", 0, client.session).
		Store(&secret); err != nil {
		return "", false, err
	}
	if secret.Session != client.session || len(secret.Parameters) != 0 {
		return "", false, errors.New("secret service returned an invalid plain-session secret")
	}
	return string(secret.Value), true, nil
}

func (linuxSecretServiceBackend) Delete(key string) error {
	client, err := openSecretService()
	if err != nil {
		return err
	}
	defer client.close()

	items, err := client.searchService(secretServiceSearchAttributes(key, false))
	if err != nil {
		return err
	}
	if len(items) == 0 {
		collection, err := client.defaultCollection(false)
		if err != nil {
			return err
		}
		if collection == "" {
			return nil
		}
		if err := client.object(collection).
			Call(secretCollectionInterface+".SearchItems", 0, secretServiceSearchAttributes(key, false)).
			Store(&items); err != nil {
			return err
		}
	}
	for _, item := range items {
		if err := client.unlock(item, secretItemInterface); err != nil {
			return err
		}
		var prompt dbus.ObjectPath
		if err := client.object(item).Call(secretItemInterface+".Delete", 0).Store(&prompt); err != nil {
			return err
		}
		if prompt != "" && prompt != "/" {
			if _, err := client.prompt(prompt); err != nil {
				return err
			}
		}
	}
	return nil
}
