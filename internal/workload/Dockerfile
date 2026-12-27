FROM docker:cli

# ttyd (Web-Terminal), bash sowie die Editoren nano und micro installieren
RUN apk add --no-cache ttyd bash nano micro

WORKDIR /srv/stacks

# Startet das Web-Terminal mit Schreibzugriff (-W) auf Port 7681
CMD ["ttyd", "-W", "-p", "7681", "bash"]
