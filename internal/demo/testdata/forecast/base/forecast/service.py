from fastapi import FastAPI, HTTPException

from forecast.model import Model
from forecast.stations import latest_measurements

app = FastAPI()


@app.get("/forecast/{station}")
def forecast(station: str, days: int = 3) -> dict:
    """Predict the weather at a station."""
    if not 1 <= days <= 7:
        raise HTTPException(400, "days must be between 1 and 7")
    model = Model.load("models/latest.npz")
    measurements = latest_measurements(station)
    if not measurements:
        raise HTTPException(404, f"no measurements for {station}")
    return {"station": station, "days": model.predict(measurements, days)}
