def wind_chill(celsius: float, wind_kmh: float) -> float:
    """How cold it feels in the wind, by the formula of Environment Canada."""
    if celsius > 10 or wind_kmh < 4.8:
        return celsius
    factor = wind_kmh**0.16
    chill = 13.12 + 0.6215 * celsius - 11.37 * factor + 0.3965 * celsius * factor
    return max(chill, -40)
