package migration

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/alireza0/s-ui/config"
	"github.com/alireza0/s-ui/util/common"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// mieruPasswordLength matches what the panel generates for a new client.
const mieruPasswordLength = 16

// fuiMigrate brings a database written by S-UI, or an older F-UI, up to what
// F-UI needs. It only adds what is missing, so it runs on every start and is
// safe to repeat; the S-UI schema version is left to MigrateDb.
func fuiMigrate() error {
	db, err := gorm.Open(sqlite.Open(config.GetDBPath()))
	if err != nil {
		return err
	}
	defer func() {
		if sqlDB, e := db.DB(); e == nil {
			_ = sqlDB.Close()
		}
	}()
	if !db.Migrator().HasTable("clients") {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		changed, err := addMieruClientConfig(tx)
		if err != nil {
			return err
		}
		if changed > 0 {
			fmt.Printf("f-ui: added mieru credentials to %d client(s)\n", changed)
		}
		changed, err = addMTProtoClientConfig(tx)
		if err != nil {
			return err
		}
		if changed > 0 {
			fmt.Printf("f-ui: added Telegram proxy secrets to %d client(s)\n", changed)
		}
		changed, err = addTrustTunnelClientConfig(tx)
		if err != nil {
			return err
		}
		if changed > 0 {
			fmt.Printf("f-ui: added TrustTunnel credentials to %d client(s)\n", changed)
		}
		return nil
	})
}

// addTrustTunnelClientConfig gives every client a TrustTunnel login: the
// client name, so traffic is counted against the right client, and its own
// password.
func addTrustTunnelClientConfig(tx *gorm.DB) (int, error) {
	var clients []clientRow
	if err := tx.Raw("SELECT id, name, config FROM clients").Scan(&clients).Error; err != nil {
		return 0, err
	}
	changed := 0
	for _, client := range clients {
		cfg := map[string]json.RawMessage{}
		if len(client.Config) > 0 {
			if err := json.Unmarshal(client.Config, &cfg); err != nil {
				continue
			}
		}
		if _, exists := cfg["trusttunnel"]; exists {
			continue
		}
		entry, err := json.Marshal(map[string]string{
			"username": client.Name,
			"password": common.Random(mieruPasswordLength),
		})
		if err != nil {
			return 0, err
		}
		cfg["trusttunnel"] = entry
		encoded, err := json.Marshal(cfg)
		if err != nil {
			return 0, err
		}
		if err := tx.Exec("UPDATE clients SET config = ? WHERE id = ?", encoded, client.Id).Error; err != nil {
			return 0, err
		}
		changed++
	}
	return changed, nil
}

// addMieruClientConfig gives every client a mieru user. The username is the
// client name, which the panel keeps in step on rename, so traffic is counted
// against the right client.
func addMieruClientConfig(tx *gorm.DB) (int, error) {
	var clients []clientRow
	if err := tx.Raw("SELECT id, name, config FROM clients").Scan(&clients).Error; err != nil {
		return 0, err
	}
	changed := 0
	for _, client := range clients {
		cfg := map[string]json.RawMessage{}
		if len(client.Config) > 0 {
			if err := json.Unmarshal(client.Config, &cfg); err != nil {
				fmt.Printf("f-ui: skipping client %q, cannot parse config: %v\n", client.Name, err)
				continue
			}
		}
		if _, exists := cfg["mieru"]; exists {
			continue
		}
		entry, err := json.Marshal(map[string]string{
			"username": client.Name,
			"password": common.Random(mieruPasswordLength),
		})
		if err != nil {
			return 0, err
		}
		cfg["mieru"] = entry
		encoded, err := json.Marshal(cfg)
		if err != nil {
			return 0, err
		}
		if err := tx.Exec("UPDATE clients SET config = ? WHERE id = ?", encoded, client.Id).Error; err != nil {
			return 0, err
		}
		changed++
	}
	return changed, nil
}

// addMTProtoClientConfig gives every client its own Telegram proxy secret,
// 16 random bytes in hex, named after the client like the other protocols.
func addMTProtoClientConfig(tx *gorm.DB) (int, error) {
	var clients []clientRow
	if err := tx.Raw("SELECT id, name, config FROM clients").Scan(&clients).Error; err != nil {
		return 0, err
	}
	changed := 0
	for _, client := range clients {
		cfg := map[string]json.RawMessage{}
		if len(client.Config) > 0 {
			if err := json.Unmarshal(client.Config, &cfg); err != nil {
				continue
			}
		}
		if _, exists := cfg["mtproto"]; exists {
			continue
		}
		key := make([]byte, 16)
		if _, err := rand.Read(key); err != nil {
			return 0, err
		}
		entry, err := json.Marshal(map[string]string{
			"name":   client.Name,
			"secret": hex.EncodeToString(key),
		})
		if err != nil {
			return 0, err
		}
		cfg["mtproto"] = entry
		encoded, err := json.Marshal(cfg)
		if err != nil {
			return 0, err
		}
		if err := tx.Exec("UPDATE clients SET config = ? WHERE id = ?", encoded, client.Id).Error; err != nil {
			return 0, err
		}
		changed++
	}
	return changed, nil
}
