FROM python:3.12-slim
WORKDIR /app
COPY mcp_server.py amazon_listing.py listings.json fit_rules.json ./
ENV PYTHONUNBUFFERED=1
USER 65534:65534
EXPOSE 8099
CMD ["python", "mcp_server.py"]
