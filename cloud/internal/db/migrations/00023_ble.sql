-- +goose Up
-- Bluetooth setup (P13, ADR 0018). Each organization has a beacon key: its
-- claimed screens advertise a token rotating under it, which only the
-- organization's screens and phones can recognize. Sealed with the data
-- key, and made the first time it's needed. owner_service turns the owner
-- service (Wi-Fi changes and identify over BLE) off for an organization.
ALTER TABLE organizations
    ADD COLUMN ble_beacon_key TEXT,
    ADD COLUMN ble_owner_service BOOLEAN NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE organizations DROP COLUMN ble_owner_service, DROP COLUMN ble_beacon_key;
