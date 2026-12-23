from functools import lru_cache
from pathlib import Path

from fastapi import FastAPI, HTTPException

from forecast.model import Model
from forecast.stations import latest_measurements

MODEL = Path("models/latest.npz")

app = FastAPI()


@lru_cache(maxsize=1)
def load_model(changed_at: float) -> Model:
    """Keep the model in memory until its file changes."""
    return Model.load(MODEL)


@app.get("/forecast/{station}")
def forecast(station: str, days: int = 3) -> dict:
    """Predict the weather at a station."""
    if not 1 <= days <= 7:
        raise HTTPException(400, "days must be between 1 and 7")
    model = load_model(MODEL.stat().st_mtime)
    measurements = latest_measurements(station)
    if not measurements:
        raise HTTPException(404, f"no measurements for {station}")
    return {"station": station, "days": model.predict(measurements, days)}
