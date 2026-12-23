//! Reads the air pressure from the BMP390.

use embedded_hal::i2c::I2c;

const ADDRESS: u8 = 0x77;
const PRESSURE: u8 = 0x04;

pub struct Barometer<B> {
    bus: B,
}

impl<B: I2c> Barometer<B> {
    pub fn new(bus: B) -> Self {
        Self { bus }
    }

    /// Returns the raw pressure. The caller must still apply the calibration.
    pub fn read_raw(&mut self) -> Result<u32, B::Error> {
        let mut data = [0; 3];
        self.bus.write_read(ADDRESS, &[PRESSURE], &mut data)?;
        Ok(u32::from_le_bytes([data[0], data[1], data[2], 0]))
    }
}
