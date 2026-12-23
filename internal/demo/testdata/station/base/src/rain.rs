//! Counts the tips of the bucket in the rain gauge.

/// Millimeters of rain for each tip of the bucket.
const MM_PER_TIP: f32 = 0.2794;

#[derive(Default)]
pub struct RainGauge {
    tips: u32,
}

impl RainGauge {
    /// Called by the interrupt of the reed switch.
    pub fn on_tip(&mut self) {
        self.tips += 1;
    }

    /// Returns the rain since the last call.
    pub fn take(&mut self) -> f32 {
        let tips = core::mem::take(&mut self.tips);
        tips as f32 * MM_PER_TIP
    }
}
